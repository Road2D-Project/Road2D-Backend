package repository_test

import (
	"errors"
	"testing"

	assetModel "Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/repository"
	"Road-To-Destination-BE/module/conversation/service"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func TestConversationMediaFiltersPaginatesAttachmentsAndEnforcesAccess(t *testing.T) {
	f := newMediaFixture(t)
	media := service.NewConversationMediaService(repository.NewMessageAssetRepository(f.db, f.factory))
	image1 := f.asset(t, f.actor, f.conversation, "image/png")
	video := f.asset(t, f.actor, f.conversation, "video/mp4")
	image2 := f.asset(t, f.actor, f.conversation, "image/jpeg")
	audio := f.asset(t, f.actor, f.conversation, "audio/mpeg")
	processing := f.asset(t, f.actor, f.conversation, "image/png")
	first, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, request.CreateMessageRequest{
		ClientMessageID: uuid.New(), AssetIDs: []uuid.UUID{image1, video, image2, audio, processing}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&assetModel.MediaAsset{}).Where("id=?", processing).Update("status", enum.PROCESSING).Error; err != nil {
		t.Fatal(err)
	}
	viewerVideo := f.asset(t, f.viewer, f.conversation, "video/webm")
	if _, _, err := f.messages.CreateMessage(t.Context(), f.viewer, f.conversation, request.CreateMessageRequest{ClientMessageID: uuid.New(), AssetIDs: []uuid.UUID{viewerVideo}}); err != nil {
		t.Fatal(err)
	}
	deletedImage := f.asset(t, f.actor, f.conversation, "image/png")
	deleted, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, request.CreateMessageRequest{ClientMessageID: uuid.New(), AssetIDs: []uuid.UUID{deletedImage}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.messages.DeleteMessage(t.Context(), f.actor, f.conversation, deleted.ID); err != nil {
		t.Fatal(err)
	}
	foreign := f.asset(t, f.actor, f.other, "image/png")
	if _, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.other, request.CreateMessageRequest{ClientMessageID: uuid.New(), AssetIDs: []uuid.UUID{foreign}}); err != nil {
		t.Fatal(err)
	}
	cursor := ""
	for i, want := range []uuid.UUID{viewerVideo, image1, video, image2} {
		page, err := media.ListMedia(t.Context(), f.viewer, f.conversation, request.ListConversationMediaRequest{Limit: 1, Cursor: cursor})
		if err != nil || len(page.Media) != 1 || page.Media[0].AssetID != want {
			t.Fatalf("page %d: %+v %v", i, page, err)
		}
		item := page.Media[0]
		if item.SenderID == nil || item.SenderUsername == nil || *item.SenderUsername == "" || item.URL == "" || item.CreatedTime.IsZero() {
			t.Fatalf("missing media/sender metadata: %+v", item)
		}
		if page.HasMore != (i < 3) || (page.NextCursor != "") != page.HasMore {
			t.Fatalf("page boundary: %+v", page)
		}
		cursor = page.NextCursor
	}
	images, err := media.ListMedia(t.Context(), f.viewer, f.conversation, request.ListConversationMediaRequest{Type: "image"})
	if err != nil || len(images.Media) != 2 || images.Media[0].AssetID != image1 || images.Media[1].AssetID != image2 {
		t.Fatalf("images: %+v %v", images, err)
	}
	videos, err := media.ListMedia(t.Context(), f.viewer, f.conversation, request.ListConversationMediaRequest{Type: "video", SenderID: &f.actor})
	if err != nil || len(videos.Media) != 1 || videos.Media[0].AssetID != video || videos.Media[0].MessageID != first.ID || *videos.Media[0].SenderID != f.actor {
		t.Fatalf("sender + type filter: %+v %v", videos, err)
	}
	empty, err := media.ListMedia(t.Context(), f.viewer, f.conversation, request.ListConversationMediaRequest{SenderID: &f.outside})
	if err != nil || empty.Media == nil || len(empty.Media) != 0 || empty.HasMore {
		t.Fatalf("empty result: %+v %v", empty, err)
	}
	for _, id := range []uuid.UUID{f.other, uuid.New()} {
		if _, err := media.ListMedia(t.Context(), f.viewer, id, request.ListConversationMediaRequest{}); !errors.Is(err, repository.ErrConversationNotFound) {
			t.Fatalf("foreign conversation: %v", err)
		}
	}
	if _, err := media.ListMedia(t.Context(), f.outside, f.conversation, request.ListConversationMediaRequest{}); !errors.Is(err, repository.ErrConversationNotFound) {
		t.Fatalf("outsider: %v", err)
	}
	if err := f.db.Model(&tripModel.TripMember{}).Where("trip_id=? AND user_id=?", f.trip, f.viewer).Update("status", enum.MembershipKicked).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := media.ListMedia(t.Context(), f.viewer, f.conversation, request.ListConversationMediaRequest{}); !errors.Is(err, repository.ErrConversationNotFound) {
		t.Fatalf("kicked member: %v", err)
	}
}
