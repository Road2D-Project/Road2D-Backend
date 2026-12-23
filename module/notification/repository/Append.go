package repository

import (
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/share/outbox"
	"encoding/json"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Append must receive the transaction that writes the triggering domain change.
func Append(tx *gorm.DB, recipient, actor uuid.UUID, kind string, data model.Data) error {
	if recipient == actor {
		return nil
	}
	if recipient == uuid.Nil || actor == uuid.Nil {
		return ErrInvalidNotification
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	row := model.Notification{RecipientID: recipient, ActorID: &actor, Type: kind, Data: payload}
	if err := tx.Create(&row).Error; err != nil {
		return err
	}
	return appendEvent(tx, recipient, row.ID, model.EventCreated, struct {
		NotificationID uuid.UUID `json:"notificationId"`
	}{row.ID})
}

func appendEvent(tx *gorm.DB, recipient, aggregate uuid.UUID, kind string, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return tx.Create(&outbox.Event{Type: kind, AggregateID: aggregate, RecipientUserID: &recipient, Payload: encoded}).Error
}
