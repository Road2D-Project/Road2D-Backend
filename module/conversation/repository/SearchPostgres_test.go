package repository_test

import (
	"errors"
	"testing"

	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/repository"
	"github.com/google/uuid"
)

func TestConversationAndMessageSearch(t *testing.T) {
	f := newMediaFixture(t)
	if err := f.db.Exec(`UPDATE conversations SET name = ? WHERE id = ?`, "Phượt Tà Xùa", f.conversation).Error; err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"Địa chỉ homestay", "tin khác", "Homestay thứ hai"} {
		if _, _, err := f.messages.CreateMessage(t.Context(), f.actor, f.conversation, request.CreateMessageRequest{ClientMessageID: uuid.New(), Text: body}); err != nil {
			t.Fatal(err)
		}
	}
	rooms, err := f.reads.ListConversations(t.Context(), f.viewer, request.ListConversationsRequest{Q: "ta xua", UnreadOnly: true})
	if err != nil || len(rooms.Conversations) != 1 || rooms.Conversations[0].ID != f.conversation {
		t.Fatalf("rooms: %+v %v", rooms, err)
	}
	page, err := f.reads.ListMessages(t.Context(), f.viewer, f.conversation, request.ListMessagesRequest{Q: "HOMESTAY", Limit: 1})
	if err != nil || len(page.Messages) != 1 || !page.HasMore || page.NextBeforeSeq == nil {
		t.Fatalf("first page: %+v %v", page, err)
	}
	page, err = f.reads.ListMessages(t.Context(), f.viewer, f.conversation, request.ListMessagesRequest{Q: "homestay", Limit: 1, BeforeSeq: page.NextBeforeSeq})
	if err != nil || len(page.Messages) != 1 || page.HasMore {
		t.Fatalf("second page: %+v %v", page, err)
	}
	_, err = f.reads.ListMessages(t.Context(), f.outside, f.conversation, request.ListMessagesRequest{Q: "homestay"})
	if !errors.Is(err, repository.ErrConversationNotFound) {
		t.Fatalf("outsider: %v", err)
	}
}
