package repository_test

import (
	assetAccess "Road-To-Destination-BE/module/asset/access"
	assetModel "Road-To-Destination-BE/module/asset/model"
	assetService "Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/social"
	commentModel "Road-To-Destination-BE/module/social/comment/model"
	commentRequest "Road-To-Destination-BE/module/social/comment/model/request"
	commentRepository "Road-To-Destination-BE/module/social/comment/repository"
	commentService "Road-To-Destination-BE/module/social/comment/service"
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/integration"
	"Road-To-Destination-BE/module/social/internal/persistence"
	postRequest "Road-To-Destination-BE/module/social/post/model/request"
	"Road-To-Destination-BE/utils/enum"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"testing"
)

func commentMediaService(t *testing.T, db *gorm.DB) *commentService.CommentService {
	t.Helper()
	records := commentRepository.NewCommentRepository(db).WithCommentAssets(func(tx *gorm.DB) persistence.ContentAssetStore {
		return integration.NewAssetAdapter(assetAccess.NewContentAssets(tx), postMediaSigner{})
	})
	codec, err := common.NewCursorCodec([]byte("a sufficiently long test cursor secret"))
	if err != nil {
		t.Fatal(err)
	}
	return commentService.NewCommentService(records.Transaction, records, codec)
}

func TestCommentWithoutAssetsPreservesLegacyRetryHash(t *testing.T) {
	db := integrationDatabase(t)
	actor := integrationUser(t, db)
	posts := postMediaService(t, db)
	audience := enum.PostAudienceAuthenticated
	post, err := posts.Create(t.Context(), actor, postRequest.CreatePostRequest{ClientOperationID: uuid.New(), Audience: &audience, Body: common.Optional[string]{Present: true, Value: "post"}})
	if err != nil {
		t.Fatal(err)
	}
	operation := uuid.New()
	hash, err := common.RequestHash(struct {
		PostID   uuid.UUID
		ParentID *uuid.UUID
		Body     string
	}{post.ID, nil, "legacy"})
	if err != nil {
		t.Fatal(err)
	}
	row := commentModel.PostComment{PostID: post.ID, AuthorID: &actor, Body: "legacy", ClientOperationID: operation, RequestHash: hash, Revision: 1}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	view, err := commentMediaService(t, db).Create(t.Context(), actor, post.ID, commentRequest.CreateCommentRequest{ClientOperationID: operation, Body: "legacy"})
	if err != nil || !view.Replayed || view.ID != row.ID {
		t.Fatalf("legacy replay: %v", err)
	}
}

func TestCommentAssetsShareLifecycleAndFollowPostPrivacy(t *testing.T) {
	db := integrationDatabase(t)
	owner, author, other := integrationUser(t, db), integrationUser(t, db), integrationUser(t, db)
	posts, comments := postMediaService(t, db), commentMediaService(t, db)
	audience := enum.PostAudienceAuthenticated
	post, err := posts.Create(t.Context(), owner, postRequest.CreatePostRequest{ClientOperationID: uuid.New(), Audience: &audience, Body: common.Optional[string]{Present: true, Value: "parent post"}})
	if err != nil {
		t.Fatal(err)
	}
	first, second, foreign := confirmedPostAsset(t, db, author), confirmedPostAsset(t, db, author), confirmedPostAsset(t, db, other)
	input := commentRequest.CreateCommentRequest{ClientOperationID: uuid.New(), Body: "a moment", AssetIDs: []uuid.UUID{first, foreign}}
	if _, err := comments.Create(t.Context(), author, post.ID, input); !errors.Is(err, common.ErrNotFound) {
		t.Fatalf("foreign claim: %v", err)
	}
	var asset assetModel.MediaAsset
	if err := db.First(&asset, "id = ?", first).Error; err != nil || asset.ClaimedAt != nil {
		t.Fatalf("partial comment claim survived: %v", err)
	}
	var count int64
	db.Model(&commentModel.PostComment{}).Count(&count)
	if count != 0 {
		t.Fatal("failed comment survived")
	}
	input.AssetIDs = []uuid.UUID{second, first}
	root, err := comments.Create(t.Context(), author, post.ID, input)
	if err != nil || len(root.Assets) != 2 || root.Assets[0].AssetID != second {
		t.Fatalf("root assets: %v", err)
	}
	replay, err := comments.Create(t.Context(), author, post.ID, input)
	if err != nil || !replay.Replayed || replay.ID != root.ID {
		t.Fatalf("claim replay: %v", err)
	}
	// A shared asset cannot be claimed by a Post after a Comment has claimed it.
	if _, err := posts.Create(t.Context(), author, postRequest.CreatePostRequest{ClientOperationID: uuid.New(), Audience: &audience, AssetIDs: []uuid.UUID{first}}); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("cross-kind reuse: %v", err)
	}
	policy := social.NewAssetReadAuthorizer(db)
	if err := policy.AuthorizeAttachmentRead(t.Context(), other, first); err != nil {
		t.Fatalf("public parent: %v", err)
	}
	listed, err := comments.List(t.Context(), other, post.ID, nil, common.PageQuery{Limit: 20})
	if err != nil || len(listed.Items) != 1 || len(listed.Items[0].Assets) != 2 {
		t.Fatalf("list assets: %v", err)
	}
	// Only the comment author edits; the Post owner may moderate by deleting.
	if _, err := comments.Update(t.Context(), owner, post.ID, root.ID, commentRequest.UpdateCommentRequest{ExpectedRevision: 1, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{}}}); !errors.Is(err, common.ErrForbidden) {
		t.Fatalf("post owner edited someone else's media: %v", err)
	}
	patched, err := comments.Update(t.Context(), author, post.ID, root.ID, commentRequest.UpdateCommentRequest{ExpectedRevision: 1, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{first, second}}})
	if err != nil || patched.Body == nil || *patched.Body != "a moment" || patched.Assets[0].AssetID != first {
		t.Fatalf("media-only reorder: %v", err)
	}
	if _, err := comments.Update(t.Context(), author, post.ID, root.ID, commentRequest.UpdateCommentRequest{ExpectedRevision: 1, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{}}}); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	patched, err = comments.Update(t.Context(), author, post.ID, root.ID, commentRequest.UpdateCommentRequest{ExpectedRevision: 2, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{first}}})
	if err != nil || len(patched.Assets) != 1 {
		t.Fatalf("detach: %v", err)
	}
	asset = assetModel.MediaAsset{}
	if err := db.First(&asset, "id = ?", second).Error; err != nil || asset.Status != enum.DELETING || asset.CleanupAfter == nil {
		t.Fatalf("detach intent: %v", err)
	}
	private := enum.PostAudiencePrivate
	if _, err := posts.Update(t.Context(), owner, post.ID, postRequest.UpdatePostRequest{ExpectedRevision: 1, Audience: common.Optional[enum.PostAudience]{Present: true, Value: private}}); err != nil {
		t.Fatal(err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), author, first); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("uploader bypassed private parent: %v", err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), owner, first); err != nil {
		t.Fatalf("private post owner: %v", err)
	}
	if _, err := posts.Update(t.Context(), owner, post.ID, postRequest.UpdatePostRequest{ExpectedRevision: 2, Audience: common.Optional[enum.PostAudience]{Present: true, Value: audience}}); err != nil {
		t.Fatal(err)
	}
	replyAsset := confirmedPostAsset(t, db, other)
	reply, err := comments.Create(t.Context(), other, post.ID, commentRequest.CreateCommentRequest{ClientOperationID: uuid.New(), ParentCommentID: &root.ID, Body: "reply", AssetIDs: []uuid.UUID{replyAsset}})
	if err != nil || len(reply.Assets) != 1 {
		t.Fatalf("reply media: %v", err)
	}
	if err := comments.Delete(t.Context(), owner, post.ID, root.ID); err != nil {
		t.Fatal(err)
	}
	listed, err = comments.List(t.Context(), other, post.ID, nil, common.PageQuery{Limit: 20})
	if err != nil || len(listed.Items) != 1 || listed.Items[0].DeletedAt == nil || len(listed.Items[0].Assets) != 0 {
		t.Fatalf("root tombstone leaked media: %v", err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), author, first); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("deleted comment media visible: %v", err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), other, replyAsset); err != nil {
		t.Fatalf("root deletion removed live reply media: %v", err)
	}
	if err := posts.Delete(t.Context(), owner, post.ID); err != nil {
		t.Fatal(err)
	}
	asset = assetModel.MediaAsset{}
	if err := db.First(&asset, "id = ?", replyAsset).Error; err != nil || asset.Status != enum.DELETING || asset.CleanupAfter == nil {
		t.Fatalf("post deletion missed reply asset: %v", err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), other, replyAsset); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("deleted post media visible: %v", err)
	}
}
