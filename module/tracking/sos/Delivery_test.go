package sos

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"Road-To-Destination-BE/module/realtime"
	"Road-To-Destination-BE/module/share/outbox"
	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/model/response"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type deliveryRooms struct {
	exists                bool
	lookupErr, publishErr error
	accepted              bool
	events                []realtime.ServerEvent
}

func (r *deliveryRooms) HasRoom(context.Context, string) (bool, error) { return r.exists, r.lookupErr }
func (r *deliveryRooms) PublishToRoom(_ context.Context, _ string, event realtime.ServerEvent) (bool, error) {
	r.events = append(r.events, event)
	return r.accepted, r.publishErr
}

type deliveryReader struct {
	row   *model.SOS
	calls int
}

func (r *deliveryReader) LatestForDelivery(context.Context, uuid.UUID, uuid.UUID) (*model.SOS, error) {
	r.calls++
	return r.row, nil
}

func TestSOSDeliverySkipsOfflineRoomsAndPropagatesRetryableFailures(t *testing.T) {
	trip, user := uuid.New(), uuid.New()
	payload, _ := json.Marshal(model.Change{TripID: trip, UserID: user})
	event := outbox.Event{Type: model.EventChanged, Payload: payload}
	for _, tc := range []struct {
		name  string
		rooms deliveryRooms
		want  error
		read  bool
	}{
		{"offline", deliveryRooms{}, nil, false},
		{"hub shutting down", deliveryRooms{lookupErr: realtime.ErrRoomClosed}, realtime.ErrRoomClosed, false},
		{"queue full", deliveryRooms{exists: true, publishErr: realtime.ErrRoomQueueFull}, realtime.ErrRoomQueueFull, true},
		{"room closed between lookup and enqueue", deliveryRooms{exists: true}, nil, true},
		{"queued", deliveryRooms{exists: true, accepted: true}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := &deliveryReader{row: &model.SOS{Base: utils.Base{ID: uuid.New()}, TripID: trip, UserID: user,
				SOSType: enum.SOSTypeHealth, Version: 5, StartAt: time.Now(), EndAt: time.Now().Add(time.Minute)}}
			err := NewDelivery(&tc.rooms, reader).Handle(t.Context(), event)
			if !errors.Is(err, tc.want) || (reader.calls > 0) != tc.read {
				t.Fatalf("delivery err=%v read=%d", err, reader.calls)
			}
			if len(tc.rooms.events) != 0 {
				queued := tc.rooms.events[0]
				var changed response.SOSChanged
				if json.Unmarshal(queued.Payload, &changed) != nil || !queued.ApplyToModule || queued.Type != model.EventChanged || changed.SOS.Version != 5 {
					t.Fatalf("wrong module event: %+v", queued)
				}
			}
		})
	}
}
