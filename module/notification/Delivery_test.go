package notification

import (
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/model/response"
	"Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/realtime"
	"Road-To-Destination-BE/module/share/outbox"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"testing"
	"time"
)

type stubPersonal struct {
	online bool
	err    error
	events []realtime.ServerEvent
	room   string
}

func (p *stubPersonal) HasRoom(context.Context, string) (bool, error) { return p.online, nil }
func (p *stubPersonal) PublishToRoom(_ context.Context, room string, event realtime.ServerEvent) (bool, error) {
	p.room = room
	p.events = append(p.events, event)
	return p.online, p.err
}

type stubReader struct {
	calls int
	user  uuid.UUID
	row   *response.NotificationResponse
	err   error
}

func (r *stubReader) Get(_ context.Context, user, id uuid.UUID) (*response.NotificationResponse, error) {
	r.calls++
	r.user = user
	return r.row, r.err
}

func createdEvent(user, id uuid.UUID) outbox.Event {
	payload, _ := json.Marshal(map[string]uuid.UUID{"notificationId": id})
	event := outbox.Event{Type: model.EventCreated, AggregateID: id, RecipientUserID: &user, Payload: payload}
	event.ID = uuid.New()
	return event
}

func TestOfflineDeliveryCompletesWithoutLoadingInboxOrCreatingRoom(t *testing.T) {
	personal, reads := &stubPersonal{}, &stubReader{}
	if err := NewDelivery(personal, reads).Handle(t.Context(), createdEvent(uuid.New(), uuid.New())); err != nil {
		t.Fatal(err)
	}
	if reads.calls != 0 || len(personal.events) != 0 {
		t.Fatal("offline event accessed inbox or published")
	}
}

func TestDeliveryUsesCurrentReadStateRecipientAndStableEventID(t *testing.T) {
	user, id := uuid.New(), uuid.New()
	readAt := time.Now().UTC()
	personal := &stubPersonal{online: true}
	reads := &stubReader{row: &response.NotificationResponse{ID: id, ReadAt: &readAt}}
	event := createdEvent(user, id)
	if err := NewDelivery(personal, reads).Handle(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	if personal.room != user.String() || personal.events[0].RecipientUserID != user || reads.user != user {
		t.Fatal("notification crossed recipient scope")
	}
	var payload struct {
		EventID      uuid.UUID                     `json:"eventId"`
		Notification response.NotificationResponse `json:"notification"`
	}
	if json.Unmarshal(personal.events[0].Payload, &payload) != nil || payload.EventID != event.ID || payload.Notification.ReadAt == nil {
		t.Fatal("late creation event lost read state or dedup ID")
	}
}

func TestQueueFullRetriesAndDeletedNotificationCompletes(t *testing.T) {
	personal := &stubPersonal{online: true, err: realtime.ErrRoomQueueFull}
	reads := &stubReader{row: &response.NotificationResponse{}}
	delivery := NewDelivery(personal, reads)
	event := createdEvent(uuid.New(), uuid.New())
	if err := delivery.Handle(t.Context(), event); !errors.Is(err, realtime.ErrRoomQueueFull) {
		t.Fatalf("queue failure = %v", err)
	}
	reads.err = repository.ErrNotFound
	if err := delivery.Handle(t.Context(), event); err != nil {
		t.Fatal(err)
	}
}

func TestDeliveryRejectsMissingRecipientAndWrongNotificationID(t *testing.T) {
	delivery := NewDelivery(&stubPersonal{online: true}, &stubReader{})
	event := createdEvent(uuid.New(), uuid.New())
	event.AggregateID = uuid.New()
	if err := delivery.Handle(t.Context(), event); !errors.Is(err, outbox.ErrUnavailable) {
		t.Fatal("mismatched notification accepted")
	}
	event.RecipientUserID = nil
	if err := delivery.Handle(t.Context(), event); !errors.Is(err, outbox.ErrUnavailable) {
		t.Fatal("missing private recipient accepted")
	}
}
