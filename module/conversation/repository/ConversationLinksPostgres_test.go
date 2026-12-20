package repository_test

import (
	"errors"
	"testing"

	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/model/response"
	"Road-To-Destination-BE/module/conversation/repository"
	"Road-To-Destination-BE/module/conversation/service"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func TestConversationLinksFiltersBeforePaginationAndReflectsEdits(t *testing.T) {
	f := newMediaFixture(t)
	svc := service.NewConversationLinksService(repository.NewConversationRepository(f.db))
	send := func(actor, conversation uuid.UUID, text string, assets ...uuid.UUID) *response.MessageResponse {
		t.Helper()
		message, _, err := f.messages.CreateMessage(t.Context(), actor, conversation, request.CreateMessageRequest{ClientMessageID: uuid.New(), Text: text, AssetIDs: assets})
		if err != nil {
			t.Fatal(err)
		}
		return message
	}
	first := send(f.actor, f.conversation, "Xem (https://example.com/one), rồi www.example.test/two.")
	send(f.actor, f.conversation, "No link: https:// http://? www. abchttps://example.test name@www.example.test")
	image := f.asset(t, f.viewer, f.conversation, "image/png")
	caption := send(f.viewer, f.conversation, "Caption https://example.com/photo", image)
	deleted := send(f.actor, f.conversation, "Deleted https://example.com/deleted")
	if err := f.messages.DeleteMessage(t.Context(), f.actor, f.conversation, deleted.ID); err != nil {
		t.Fatal(err)
	}
	changed := send(f.actor, f.conversation, "Will edit later")
	send(f.actor, f.other, "Foreign https://example.com/foreign")
	// A plain newest message must not take the only slot of the link page.
	send(f.actor, f.conversation, "Most recent plain text")
	firstPage, err := svc.ListLinks(t.Context(), f.viewer, f.conversation, request.ListConversationLinksRequest{Limit: 1})
	if err != nil || len(firstPage.Links) != 1 || firstPage.Links[0].MessageID != caption.ID || !firstPage.HasMore {
		t.Fatalf("caption page: %+v, %v", firstPage, err)
	}
	item := firstPage.Links[0]
	if item.SenderID == nil || *item.SenderID != f.viewer || item.SenderUsername == nil || *item.SenderUsername == "" || item.CreatedTime.IsZero() || len(item.URLs) != 1 || item.URLs[0] != "https://example.com/photo" {
		t.Fatalf("missing link metadata: %+v", item)
	}
	secondPage, err := svc.ListLinks(t.Context(), f.viewer, f.conversation, request.ListConversationLinksRequest{Limit: 1, Cursor: firstPage.NextCursor})
	if err != nil || len(secondPage.Links) != 1 || secondPage.Links[0].MessageID != first.ID || secondPage.HasMore || len(secondPage.Links[0].URLs) != 2 {
		t.Fatalf("older page: %+v, %v", secondPage, err)
	}
	if _, err := f.messages.UpdateMessage(t.Context(), f.actor, f.conversation, first.ID, request.UpdateMessageRequest{Text: "Removed links", ExpectedRevision: first.Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.messages.UpdateMessage(t.Context(), f.actor, f.conversation, changed.ID, request.UpdateMessageRequest{Text: "Added HTTP://example.com/new", ExpectedRevision: changed.Revision}); err != nil {
		t.Fatal(err)
	}
	updated, err := svc.ListLinks(t.Context(), f.viewer, f.conversation, request.ListConversationLinksRequest{})
	if err != nil || len(updated.Links) != 2 || updated.Links[0].MessageID != changed.ID || updated.Links[0].EditedAt == nil || updated.Links[1].MessageID != caption.ID {
		t.Fatalf("edits were not reflected: %+v, %v", updated, err)
	}
	for _, id := range []uuid.UUID{f.other, uuid.New()} {
		if _, err := svc.ListLinks(t.Context(), f.viewer, id, request.ListConversationLinksRequest{}); !errors.Is(err, repository.ErrConversationNotFound) {
			t.Fatalf("foreign conversation accepted: %v", err)
		}
	}
	if _, err := svc.ListLinks(t.Context(), f.outside, f.conversation, request.ListConversationLinksRequest{}); !errors.Is(err, repository.ErrConversationNotFound) {
		t.Fatalf("outsider accepted: %v", err)
	}
	if err := f.db.Model(&tripModel.TripMember{}).Where("trip_id=? AND user_id=?", f.trip, f.viewer).Update("status", enum.MembershipKicked).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListLinks(t.Context(), f.viewer, f.conversation, request.ListConversationLinksRequest{}); !errors.Is(err, repository.ErrConversationNotFound) {
		t.Fatalf("kicked member accepted: %v", err)
	}
}
