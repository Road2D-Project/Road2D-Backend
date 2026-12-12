package repository_test

import (
	"Road-To-Destination-BE/internal/testutil"
	assetAccess "Road-To-Destination-BE/module/asset/access"
	assetModel "Road-To-Destination-BE/module/asset/model"
	assetService "Road-To-Destination-BE/module/asset/service"
	authModel "Road-To-Destination-BE/module/authentication/model"
	conversationAccess "Road-To-Destination-BE/module/conversation/access"
	"Road-To-Destination-BE/module/conversation/integration"
	"Road-To-Destination-BE/module/conversation/model"
	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/repository"
	"Road-To-Destination-BE/module/conversation/service"
	"Road-To-Destination-BE/module/share/configuration"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"sync"
	"testing"
	"time"
)

type mediaSigner struct{}

func (mediaSigner) DownloadURL(context.Context, string, string) (string, error) {
	return "https://example.test/view", nil
}

type mediaFixture struct {
	db                                                *gorm.DB
	actor, viewer, outside, trip, conversation, other uuid.UUID
	messages                                          *service.MessageService
	reads                                             *service.ConversationService
	factory                                           repository.MessageMediaFactory
}

func newMediaFixture(t *testing.T) *mediaFixture {
	t.Helper()
	f := &mediaFixture{db: testutil.Postgres(t)}
	if err := configuration.AutoMigrate(f.db); err != nil {
		t.Fatal(err)
	}
	ids := []*uuid.UUID{&f.actor, &f.viewer, &f.outside}
	for _, id := range ids {
		u := authModel.User{Username: uuid.NewString(), Email: uuid.NewString() + "@example.test", Password: "test"}
		if err := f.db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		*id = u.ID
	}
	for i := 0; i < 2; i++ {
		trip := tripModel.Trip{OwnerID: f.actor, Name: "Media", Status: enum.TripPlanning, MemberLimit: 15, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
		if err := f.db.Create(&trip).Error; err != nil {
			t.Fatal(err)
		}
		c := model.NewConversation(trip.ID)
		if err := f.db.Create(c).Error; err != nil {
			t.Fatal(err)
		}
		m := tripModel.TripMember{TripID: trip.ID, UserID: f.actor, Role: enum.TripRoleLeader, Status: enum.MembershipActive}
		if err := f.db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			f.trip, f.conversation = trip.ID, c.ID
			m = tripModel.TripMember{TripID: trip.ID, UserID: f.viewer, Role: enum.TripRoleMember, Status: enum.MembershipActive}
			if err := f.db.Create(&m).Error; err != nil {
				t.Fatal(err)
			}
		} else {
			f.other = c.ID
		}
	}
	f.factory = func(tx *gorm.DB) repository.MessageMediaStore {
		return integration.NewAssetMediaAdapter(assetAccess.NewContentAssets(tx), mediaSigner{})
	}
	mutations := repository.NewMutationRepository(f.db)
	f.messages = service.NewMessageService(func(ctx context.Context, actor, id uuid.UUID, run func(service.ChatWrite) error) error {
		return mutations.Transaction(ctx, actor, id, func(tx *repository.MutationRepository) error {
			return run(service.ChatWrite{Conversation: tx.Conversation, Member: tx.Member, Now: tx.Now, Messages: tx, State: tx, Events: tx, Assets: repository.NewMessageAssetRepository(tx.TransactionDB(), f.factory)})
		})
	})
	f.reads = service.NewConversationService(repository.NewConversationRepository(f.db)).WithMessageAssets(repository.NewMessageAssetRepository(f.db, f.factory))
	return f
}
func (f *mediaFixture) asset(t *testing.T, actor, conversation uuid.UUID, kind string) uuid.UUID {
	t.Helper()
	row := assetModel.MediaAsset{UploaderId: &actor, ReservedConversationID: &conversation, Status: enum.READY, ObjectPath: "final/" + uuid.NewString() + ".bin", ContentType: kind, AssetName: "media", SizeBytes: 3}
	now := time.Now().UTC()
	row.InspectedAt = &now
	if err := f.db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row.ID
}
func TestMessageAssetsSendReplayReadAndDelete(t *testing.T) {
	f := newMediaFixture(t)
	id := f.asset(t, f.actor, f.conversation, "image/png")
	audio := f.asset(t, f.actor, f.conversation, "audio/mpeg")
	in := request.CreateMessageRequest{ClientMessageID: uuid.New(), AssetIDs: []uuid.UUID{id, audio}}
	first, created, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, in)
	if err != nil || !created || len(first.Assets) != 2 || first.Kind != enum.MessageKindMedia || first.Text != nil {
		t.Fatalf("media send: %+v %v", first, err)
	}
	replay, created, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, in)
	if err != nil || created || replay.ID != first.ID || len(replay.Assets) != 2 {
		t.Fatalf("replay: %v", err)
	}
	in.Text = "different"
	if _, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, in); !errors.Is(err, service.ErrIdempotencyConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	edited, err := f.messages.UpdateMessage(t.Context(), f.actor, f.conversation, first.ID, request.UpdateMessageRequest{Text: "caption", ExpectedRevision: 1})
	if err != nil || len(edited.Assets) != 2 {
		t.Fatalf("caption edit: %v", err)
	}
	noop, err := f.messages.UpdateMessage(t.Context(), f.actor, f.conversation, first.ID, request.UpdateMessageRequest{Text: "caption", ExpectedRevision: 2})
	if err != nil || noop.Revision != 2 || len(noop.Assets) != 2 {
		t.Fatalf("caption no-op lost assets: %v", err)
	}
	history, err := f.reads.ListMessages(t.Context(), f.viewer, f.conversation, request.ListMessagesRequest{Limit: 20})
	if err != nil || len(history.Messages) != 1 || len(history.Messages[0].Assets) != 2 {
		t.Fatalf("viewer history: %v", err)
	}
	policy := conversationAccess.NewAssetAuthorizer(f.db)
	if err := policy.AuthorizeAttachmentRead(t.Context(), f.viewer, id); err != nil {
		t.Fatal(err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), f.outside, id); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("outsider: %v", err)
	}
	if err := f.db.Model(&tripModel.TripMember{}).Where("trip_id=? AND user_id=?", f.trip, f.viewer).Update("status", enum.MembershipKicked).Error; err != nil {
		t.Fatal(err)
	}
	if err := policy.AuthorizeAttachmentRead(t.Context(), f.viewer, id); !errors.Is(err, assetService.ErrAssetNotFound) {
		t.Fatalf("kicked refresh: %v", err)
	}
	if err := f.messages.DeleteMessage(t.Context(), f.actor, f.conversation, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.messages.DeleteMessage(t.Context(), f.actor, f.conversation, first.ID); err != nil {
		t.Fatal(err)
	}
	var row assetModel.MediaAsset
	if err := f.db.First(&row, "id=?", id).Error; err != nil || row.Status != enum.DELETING || row.CleanupAfter == nil {
		t.Fatalf("cleanup intent: %v", err)
	}
	history, err = f.reads.ListMessages(t.Context(), f.actor, f.conversation, request.ListMessagesRequest{Limit: 20})
	if err != nil || history.Messages[0].DeletedAt == nil || len(history.Messages[0].Assets) != 0 {
		t.Fatalf("tombstone media: %v", err)
	}
}
func TestMessageAssetsRejectForeignScopeAndRollbackClaims(t *testing.T) {
	f := newMediaFixture(t)
	own := f.asset(t, f.actor, f.conversation, "image/png")
	foreign := f.asset(t, f.outside, f.conversation, "image/png")
	wrong := f.asset(t, f.actor, f.other, "image/png")
	for _, ids := range [][]uuid.UUID{{own, foreign}, {wrong}} {
		if _, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, request.CreateMessageRequest{ClientMessageID: uuid.New(), AssetIDs: ids}); err == nil {
			t.Fatal("invalid claim accepted")
		}
	}
	var row assetModel.MediaAsset
	if err := f.db.First(&row, "id=?", own).Error; err != nil || row.ClaimedAt != nil {
		t.Fatal("partial claim survived")
	}
	var count int64
	f.db.Model(&model.Message{}).Count(&count)
	if count != 0 {
		t.Fatal("failed message survived")
	}
	if err := f.db.Transaction(func(tx *gorm.DB) error {
		return assetAccess.NewContentAssets(tx).ClaimAssets(t.Context(), f.actor, []uuid.UUID{own})
	}); !errors.Is(err, assetService.ErrAssetConflict) {
		t.Fatalf("reserved asset claimed by Social: %v", err)
	}
}
func TestMessageAssetsCascadeKeepsCleanupAndMigrationReruns(t *testing.T) {
	f := newMediaFixture(t)
	id := f.asset(t, f.actor, f.conversation, "video/mp4")
	if _, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, request.CreateMessageRequest{ClientMessageID: uuid.New(), Text: "clip", AssetIDs: []uuid.UUID{id}}); err != nil {
		t.Fatal(err)
	}
	if err := configuration.AutoMigrate(f.db); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Delete(&tripModel.Trip{Base: utils.Base{ID: f.trip}}).Error; err != nil {
		t.Fatal(err)
	}
	var asset assetModel.MediaAsset
	if err := f.db.First(&asset, "id=?", id).Error; err != nil || asset.Status != enum.DELETING || asset.CleanupAfter == nil {
		t.Fatalf("Trip cascade lost cleanup: %v", err)
	}
}

func TestConcurrentMessageAssetClaimsHaveOneWinner(t *testing.T) {
	f := newMediaFixture(t)
	id := f.asset(t, f.actor, f.conversation, "image/png")
	start := make(chan struct{})
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for i := 0; i < 2; i++ {
		workers.Go(func() {
			<-start
			_, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, request.CreateMessageRequest{ClientMessageID: uuid.New(), AssetIDs: []uuid.UUID{id}})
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
		} else if !errors.Is(err, service.ErrConflict) {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("claim winners: %d", wins)
	}
	var count int64
	f.db.Model(&model.Message{}).Count(&count)
	if count != 1 {
		t.Fatal("failed claim left a message")
	}
}
