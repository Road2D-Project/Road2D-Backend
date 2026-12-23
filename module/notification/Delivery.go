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
)

type PersonalPublisher interface {
	HasRoom(context.Context, string) (bool, error)
	PublishToRoom(context.Context, string, realtime.ServerEvent) (bool, error)
}

type NotificationReader interface {
	Get(context.Context, uuid.UUID, uuid.UUID) (*response.NotificationResponse, error)
}

type Delivery struct {
	personal PersonalPublisher
	reads    NotificationReader
}

func NewDelivery(personal PersonalPublisher, reads NotificationReader) *Delivery {
	return &Delivery{personal: personal, reads: reads}
}

func (d *Delivery) Handle(ctx context.Context, event outbox.Event) error {
	if event.RecipientUserID == nil || *event.RecipientUserID == uuid.Nil {
		return outbox.ErrUnavailable
	}
	if event.Type != model.EventCreated && event.Type != model.EventRead {
		return outbox.ErrUnavailable
	}
	user := *event.RecipientUserID
	online, err := d.personal.HasRoom(ctx, user.String())
	if err != nil || !online {
		return err
	}
	payload := struct {
		EventID      uuid.UUID                      `json:"eventId"`
		Notification *response.NotificationResponse `json:"notification,omitempty"`
		Read         *model.ReadUpdate              `json:"read,omitempty"`
	}{EventID: event.ID}
	if event.Type == model.EventCreated {
		var input struct {
			NotificationID uuid.UUID `json:"notificationId"`
		}
		if json.Unmarshal(event.Payload, &input) != nil || input.NotificationID != event.AggregateID {
			return outbox.ErrUnavailable
		}
		row, err := d.reads.Get(ctx, user, input.NotificationID)
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		payload.Notification = row
	} else {
		var update model.ReadUpdate
		if json.Unmarshal(event.Payload, &update) != nil || update.ReadAt.IsZero() || (!update.All && (update.NotificationID == nil || *update.NotificationID != event.AggregateID)) {
			return outbox.ErrUnavailable
		}
		payload.Read = &update
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	// Publish rechecks the room without creating one; absence completes delivery.
	_, err = d.personal.PublishToRoom(ctx, user.String(), realtime.ServerEvent{Type: event.Type, Payload: raw, RecipientUserID: user})
	return err
}
