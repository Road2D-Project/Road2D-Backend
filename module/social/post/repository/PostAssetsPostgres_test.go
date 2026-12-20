package repository_test

import (
	assetAccess "Road-To-Destination-BE/module/asset/access"
	assetModel "Road-To-Destination-BE/module/asset/model"
	assetRepo "Road-To-Destination-BE/module/asset/repository"
	assetService "Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/social"
	bookmarkRepository "Road-To-Destination-BE/module/social/bookmark/repository"
	feedModel "Road-To-Destination-BE/module/social/feed/model"
	feedRepository "Road-To-Destination-BE/module/social/feed/repository"
	followModel "Road-To-Destination-BE/module/social/follow/model"
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/integration"
	"Road-To-Destination-BE/module/social/internal/persistence"
	"Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/model/request"
	"Road-To-Destination-BE/module/social/post/repository"
	"Road-To-Destination-BE/module/social/post/service"
	tripAccess "Road-To-Destination-BE/module/trip/access"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type postMediaSigner struct{}

func (postMediaSigner) DownloadURL(context.Context, string, string) (string, error) {
	return "https://example.test/signed-get", nil
}

type mediaReadContext struct {
	persistence.PostContextReader
	persistence.PostAssetReader
}

func postMediaService(t *testing.T, db *gorm.DB) *service.PostService {
	t.Helper()
	media := func(tx *gorm.DB) repository.ContentAssetStore {
		return integration.NewAssetAdapter(assetAccess.NewContentAssets(tx), postMediaSigner{})
	}
	links := func(tx *gorm.DB) service.ContextLinks { return integration.NewTripAdapter(tripAccess.NewReader(tx)) }
	reads := func(tx *gorm.DB) persistence.PostContextReader {
		return mediaReadContext{integration.NewTripAdapter(tripAccess.NewReader(tx)), repository.NewPostAssets(tx, media(tx))}
	}
	records := repository.NewPostRepository(db, links, reads).WithPostAssets(media)
	codec, err := common.NewCursorCodec([]byte("a sufficiently long test cursor secret"))
	if err != nil {
		t.Fatal(err)
	}
	return service.NewPostService(records.Transaction, records, codec)
}
func confirmedPostAsset(t *testing.T, db *gorm.DB, actor uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	row := assetModel.MediaAsset{Base: utils.Base{ID: id}, UploaderId: &actor, ObjectPath: "final/" + id.String() + ".png", AssetName: "photo.png", ContentType: "image/png", SizeBytes: 331, Status: enum.READY}
	now := time.Now().UTC()
	row.InspectedAt = &now
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPostAccepts50MBImagesUpTo100MBCombinedAndRollsBackOversize(t *testing.T) {
	db := integrationDatabase(t)
	actor := integrationUser(t, db)
	svc := postMediaService(t, db)
	audience := enum.PostAudienceAuthenticated
	makeImage := func() uuid.UUID {
		id := confirmedPostAsset(t, db, actor)
		if err := db.Model(&assetModel.MediaAsset{}).Where("id = ?", id).Update("size_bytes", 50_000_000).Error; err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := makeImage(), makeImage()
	view, err := svc.Create(t.Context(), actor, request.CreatePostRequest{
		ClientOperationID: uuid.New(), Audience: &audience, AssetIDs: []uuid.UUID{first, second},
	})
	if err != nil || len(view.Assets) != 2 {
		t.Fatalf("two 50 MB photos: %v, assets=%d", err, len(view.Assets))
	}
	tooMany := []uuid.UUID{makeImage(), makeImage(), makeImage()}
	_, err = svc.Update(t.Context(), actor, view.ID, request.UpdatePostRequest{
		ExpectedRevision: view.Revision,
		AssetIDs:         common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{first, second, tooMany[0]}},
	})
	if !errors.Is(err, common.ErrInvalidInput) {
		t.Fatalf("edit ignored retained attachment size: %v", err)
	}
	_, err = svc.Create(t.Context(), actor, request.CreatePostRequest{
		ClientOperationID: uuid.New(), Audience: &audience, AssetIDs: tooMany,
	})
	if !errors.Is(err, common.ErrInvalidInput) {
		t.Fatalf("over 100 MB accepted: %v", err)
	}
	var claimed int64
	if err := db.Model(&assetModel.MediaAsset{}).Where("id IN ? AND claimed_at IS NOT NULL", tooMany).Count(&claimed).Error; err != nil || claimed != 0 {
		t.Fatalf("oversized post left claimed assets: %d, %v", claimed, err)
	}
}

func postMediaReads(tx *gorm.DB) persistence.PostContextReader {
	media := integration.NewAssetAdapter(assetAccess.NewContentAssets(tx), postMediaSigner{})
	return mediaReadContext{integration.NewTripAdapter(tripAccess.NewReader(tx)), repository.NewPostAssets(tx, media)}
}

func TestPostAssetsAreAtomicOrderedAndInheritedFromParent(t *testing.T) {
	db := integrationDatabase(t)
	author, viewer, other := integrationUser(t, db), integrationUser(t, db), integrationUser(t, db)
	first, second, foreign := confirmedPostAsset(t, db, author), confirmedPostAsset(t, db, author), confirmedPostAsset(t, db, other)
	svc := postMediaService(t, db)
	audience := enum.PostAudienceFollowers
	input := request.CreatePostRequest{ClientOperationID: uuid.New(), Audience: &audience, AssetIDs: []uuid.UUID{first, foreign}}
	if _, err := svc.Create(t.Context(), author, input); !errors.Is(err, common.ErrNotFound) {
		t.Fatalf("foreign claim: %v", err)
	}
	var row assetModel.MediaAsset
	if err := db.First(&row, "id = ?", first).Error; err != nil || row.ClaimedAt != nil {
		t.Fatalf("partial claim survived rollback: %v", err)
	}
	var count int64
	db.Model(&model.Post{}).Count(&count)
	if count != 0 {
		t.Fatal("post survived failed claim")
	}
	input.AssetIDs = []uuid.UUID{second, first}
	post, err := svc.Create(t.Context(), author, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(post.Assets) != 2 || post.Assets[0].AssetID != second || post.Assets[1].AssetID != first || post.Assets[0].URL == "" {
		t.Fatal("ordered assets missing from post view")
	}
	replay, err := svc.Create(t.Context(), author, input)
	if err != nil || !replay.Replayed || replay.ID != post.ID {
		t.Fatalf("replay reclaimed assets: %v", err)
	}
	policy := social.NewAssetReadAuthorizer(db)
	if err := policy.AuthorizeAttachmentRead(t.Context(), viewer, first); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("nonfollower: %v", err)
	}
	if err := db.Create(&followModel.UserFollow{FollowerID: viewer, FollowingID: author}).Error; err != nil {
		t.Fatal(err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), viewer, first); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(t.Context(), viewer, post.ID); err != nil {
		t.Fatal(err)
	}
	feeds := feedRepository.NewFeedRepository(db, postMediaReads)
	feed, err := feeds.List(t.Context(), feedModel.FeedQuery{ViewerID: viewer, Mode: enum.FeedModeHome}, nil, 20)
	if err != nil || len(feed) != 1 || len(feed[0].Assets) != 2 {
		t.Fatalf("feed assets: %v", err)
	}
	bookmarks := bookmarkRepository.NewBookmarkRepository(db, postMediaReads)
	if err := bookmarks.Set(t.Context(), viewer, post.ID); err != nil {
		t.Fatal(err)
	}
	saved, err := bookmarks.List(t.Context(), viewer, nil, nil, 20)
	if err != nil || len(saved) != 1 || len(saved[0].Assets) != 2 {
		t.Fatalf("bookmark assets: %v", err)
	}
	// Omitting assets preserves an asset-only post. Removing all fails and rolls back.
	private := enum.PostAudiencePrivate
	patched, err := svc.Update(t.Context(), author, post.ID, request.UpdatePostRequest{ExpectedRevision: 1, Audience: common.Optional[enum.PostAudience]{Present: true, Value: private}})
	if err != nil || len(patched.Assets) != 2 {
		t.Fatalf("omitted attachments: %v", err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), viewer, first); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("private post leaked asset: %v", err)
	}
	feed, err = feeds.List(t.Context(), feedModel.FeedQuery{ViewerID: viewer, Mode: enum.FeedModeHome}, nil, 20)
	if err != nil || len(feed) != 0 {
		t.Fatalf("private post leaked in feed: %v", err)
	}
	saved, err = bookmarks.List(t.Context(), viewer, nil, nil, 20)
	if err != nil || len(saved) != 0 {
		t.Fatalf("private post leaked in bookmarks: %v", err)
	}
	if _, err := svc.Update(t.Context(), author, post.ID, request.UpdatePostRequest{ExpectedRevision: 2, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{}}}); !errors.Is(err, common.ErrInvalidInput) {
		t.Fatalf("empty post: %v", err)
	}
	row = assetModel.MediaAsset{}
	if err := db.First(&row, "id = ?", first).Error; err != nil || row.Status != enum.READY {
		t.Fatalf("failed edit retired asset: %v", err)
	}
	// Reorder retained assets without reclaiming, then detach exactly one.
	patched, err = svc.Update(t.Context(), author, post.ID, request.UpdatePostRequest{ExpectedRevision: 2, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{first, second}}})
	if err != nil || patched.Assets[0].AssetID != first {
		t.Fatalf("reorder: %v", err)
	}
	patched, err = svc.Update(t.Context(), author, post.ID, request.UpdatePostRequest{ExpectedRevision: 3, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{first}}})
	if err != nil || len(patched.Assets) != 1 {
		t.Fatalf("detach: %v", err)
	}
	row = assetModel.MediaAsset{}
	if err := db.First(&row, "id = ?", second).Error; err != nil || row.Status != enum.DELETING || row.CleanupAfter == nil {
		t.Fatalf("durable detach: %v", err)
	}
	if _, err := assetRepo.NewAssetRepository(db).BeginOwnedAssetDeletion(t.Context(), author, first); !errors.Is(err, assetService.ErrAssetConflict) {
		t.Fatalf("direct deletion bypassed parent: %v", err)
	}
	if err := svc.Delete(t.Context(), author, post.ID); err != nil {
		t.Fatal(err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), author, first); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("deleted parent uploader bypass: %v", err)
	}
	row = assetModel.MediaAsset{}
	if err := db.First(&row, "id = ?", first).Error; err != nil || row.Status != enum.DELETING || row.CleanupAfter == nil {
		t.Fatalf("parent cleanup: %v", err)
	}
	if err := svc.Delete(t.Context(), author, post.ID); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentPostAssetClaimsHaveOnlyOneWinner(t *testing.T) {
	db := integrationDatabase(t)
	actor := integrationUser(t, db)
	id := confirmedPostAsset(t, db, actor)
	svc := postMediaService(t, db)
	audience := enum.PostAudienceAuthenticated
	start := make(chan struct{})
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for i := 0; i < 2; i++ {
		workers.Go(func() {
			<-start
			_, err := svc.Create(t.Context(), actor, request.CreatePostRequest{ClientOperationID: uuid.New(), Audience: &audience, AssetIDs: []uuid.UUID{id}})
			results <- err
		})
	}
	close(start)
	workers.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, common.ErrConflict) {
			t.Fatalf("claim loser: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("claim winners: %d", wins)
	}
	var count int64
	if err := db.Model(&model.Post{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("losing post survived: %d %v", count, err)
	}
}

func TestCleanupExpiresOnlyUnboundAssetsAndWaitsForUploadExpiry(t *testing.T) {
	db := integrationDatabase(t)
	actor := integrationUser(t, db)
	orphan, claimed := confirmedPostAsset(t, db, actor), confirmedPostAsset(t, db, actor)
	now := time.Now().UTC()
	if err := db.Model(&assetModel.MediaAsset{}).Where("id IN ?", []uuid.UUID{orphan, claimed}).Update("created_at", now.Add(-25*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		return assetAccess.NewContentAssets(tx).ClaimAssets(t.Context(), actor, []uuid.UUID{claimed})
	}); err != nil {
		t.Fatal(err)
	}
	repo := assetRepo.NewAssetRepository(db)
	if err := repo.QueueExpiredAssets(t.Context(), now, 100); err != nil {
		t.Fatal(err)
	}
	rows, err := repo.ListCleanupAssets(t.Context(), now, 100)
	if err != nil || len(rows) != 1 || rows[0].ID != orphan {
		t.Fatalf("expiry scope: %+v %v", rows, err)
	}
	expires := now.Add(15 * time.Minute)
	if err := db.Model(&assetModel.MediaAsset{}).Where("id = ?", orphan).Update("upload_expires_at", expires).Error; err != nil {
		t.Fatal(err)
	}
	rows, err = repo.ListCleanupAssets(t.Context(), now, 100)
	if err != nil || len(rows) != 0 {
		t.Fatalf("cleanup raced live upload URL: %v", err)
	}
	rows, err = repo.ListCleanupAssets(t.Context(), now.Add(2*time.Hour), 100)
	if err != nil || len(rows) != 1 {
		t.Fatalf("expired URL cleanup lost: %v", err)
	}
}
