package run

import (
	"context"

	"Road-To-Destination-BE/module/share/outbox"
	sosModel "Road-To-Destination-BE/module/tracking/sos/model"
)

// All event kinds share one dispatcher and its existing leasing/retry rules.
type eventDelivery struct {
	chat outbox.EventHandler
	sos  outbox.EventHandler
}

func (d eventDelivery) Handle(ctx context.Context, event outbox.Event) error {
	if event.Type == sosModel.EventChanged {
		return d.sos.Handle(ctx, event)
	}
	return d.chat.Handle(ctx, event)
}
