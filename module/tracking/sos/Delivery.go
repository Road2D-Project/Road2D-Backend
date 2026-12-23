package sos

import (
	"context"
	"encoding/json"
	"time"

	"Road-To-Destination-BE/module/realtime"
	"Road-To-Destination-BE/module/share/outbox"
	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/model/response"

	"github.com/google/uuid"
)

type RoomPublisher interface {
	HasRoom(context.Context, string) (bool, error)
	PublishToRoom(context.Context, string, realtime.ServerEvent) (bool, error)
}

type LatestSOSReader interface {
	LatestForDelivery(context.Context, uuid.UUID, uuid.UUID) (*model.SOS, error)
}

type Delivery struct {
	rooms  RoomPublisher
	states LatestSOSReader
}

func NewDelivery(rooms RoomPublisher, states LatestSOSReader) *Delivery {
	return &Delivery{rooms: rooms, states: states}
}

func (d *Delivery) Handle(ctx context.Context, event outbox.Event) error {
	if event.Type != model.EventChanged {
		return outbox.ErrUnavailable
	}
	var change model.Change
	if err := json.Unmarshal(event.Payload, &change); err != nil {
		return err
	}
	if change.TripID == uuid.Nil || change.UserID == uuid.Nil {
		return outbox.ErrUnavailable
	}
	room := change.TripID.String()
	exists, err := d.rooms.HasRoom(ctx, room)
	if err != nil || !exists {
		return err
	}
	// Read latest committed state, not the possibly stale source event payload.
	latest, err := d.states.LatestForDelivery(ctx, change.TripID, change.UserID)
	if err != nil || latest == nil {
		return err
	}
	payload, err := json.Marshal(response.SOSChanged{EventID: event.ID, SOS: response.FromSOS(*latest, time.Now().UTC())})
	if err != nil {
		return err
	}
	_, err = d.rooms.PublishToRoom(ctx, room, realtime.ServerEvent{Type: model.EventChanged, Payload: payload, ApplyToModule: true})
	return err
}
