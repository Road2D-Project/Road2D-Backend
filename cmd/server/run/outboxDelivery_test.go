package run

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	"context"
	"testing"

	"Road-To-Destination-BE/module/share/outbox"
	sosModel "Road-To-Destination-BE/module/tracking/sos/model"
)

type recordingDelivery struct{ types []string }

func (d *recordingDelivery) Handle(_ context.Context, event outbox.Event) error {
	d.types = append(d.types, event.Type)
	return nil
}

func TestOutboxDeliveryRoutesSOSToTrackingAndKeepsConversationEvents(t *testing.T) {
	chat, signals, inbox := &recordingDelivery{}, &recordingDelivery{}, &recordingDelivery{}
	delivery := eventDelivery{chat: chat, sos: signals, notifications: inbox}
	for _, kind := range []string{"chat.messageCreated", sosModel.EventChanged, outbox.RosterChanged, notificationModel.EventCreated, notificationModel.EventRead} {
		if err := delivery.Handle(t.Context(), outbox.Event{Type: kind}); err != nil {
			t.Fatal(err)
		}
	}
	if len(chat.types) != 2 || len(signals.types) != 1 || signals.types[0] != sosModel.EventChanged {
		t.Fatal("SOS events displaced conversation delivery")
	}
	if len(inbox.types) != 2 {
		t.Fatal("notification events did not reach personal delivery")
	}
}
