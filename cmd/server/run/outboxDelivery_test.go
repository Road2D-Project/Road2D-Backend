package run

import (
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
	chat, signals := &recordingDelivery{}, &recordingDelivery{}
	delivery := eventDelivery{chat: chat, sos: signals}
	for _, kind := range []string{"chat.messageCreated", sosModel.EventChanged, outbox.RosterChanged} {
		if err := delivery.Handle(t.Context(), outbox.Event{Type: kind}); err != nil {
			t.Fatal(err)
		}
	}
	if len(chat.types) != 2 || len(signals.types) != 1 || signals.types[0] != sosModel.EventChanged {
		t.Fatal("SOS events displaced conversation delivery")
	}
}
