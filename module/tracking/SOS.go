package tracking

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"Road-To-Destination-BE/module/realtime"
	sosModel "Road-To-Destination-BE/module/tracking/sos/model"
	sosResponse "Road-To-Destination-BE/module/tracking/sos/model/response"

	"github.com/google/uuid"
)

// OnServerEvent is never called for client-originated WS frames.
func (t *TrackingCoordinator) OnServerEvent(s realtime.Session, kind string, payload json.RawMessage) {
	if kind != "sos.changed" {
		return
	}
	var change sosResponse.SOSChanged
	if json.Unmarshal(payload, &change) != nil {
		return
	}
	t.applySOS(s, change, time.Now().UTC())
}

func (t *TrackingCoordinator) applySOS(s realtime.Session, change sosResponse.SOSChanged, now time.Time) {
	state := change.SOS
	if t.tripInformation == nil || state.TripID != t.tripInformation.TripId || state.ID == uuid.Nil || state.Version < 1 || t.tripInformation.Riders[state.UserID] == nil {
		return
	}
	if current, exists := t.sosStates[state.UserID]; exists && current.Version >= state.Version {
		return
	}
	if state.Status == sosModel.StatusActive && !now.Before(state.EndAt) {
		state.Status = sosModel.StatusExpired
	}
	if t.sosStates == nil {
		t.sosStates = make(map[uuid.UUID]sosResponse.SOSResponse)
	}
	t.sosStates[state.UserID] = cloneSOS(state)
	t.markCheckpointDirty()
	change.SOS = state
	s.Broadcast(sosModel.EventChanged, change)
}

func (t *TrackingCoordinator) expireSOS(s realtime.Session, now time.Time) {
	for user, state := range t.sosStates {
		if state.Status != sosModel.StatusActive || now.Before(state.EndAt) {
			continue
		}
		state.Status = sosModel.StatusExpired
		t.sosStates[user] = state
		t.markCheckpointDirty()
		s.Broadcast(sosModel.EventChanged, sosResponse.SOSChanged{EventID: uuid.New(), SOS: state})
	}
}

func cloneSOS(state sosResponse.SOSResponse) sosResponse.SOSResponse {
	if state.ClosedAt != nil {
		closed := *state.ClosedAt
		state.ClosedAt = &closed
	}
	return state
}

func (t *TrackingCoordinator) activeSOS(now time.Time) map[uuid.UUID]sosResponse.SOSResponse {
	active := make(map[uuid.UUID]sosResponse.SOSResponse)
	for user, state := range t.sosStates {
		if state.ActiveAt(now) {
			active[user] = cloneSOS(state)
		}
	}
	return active
}

type sosRefreshResult struct {
	states []sosModel.SOS
	err    error
}

// Refresh after join closes the race between factory loading and room insertion:
// an offline outbox delivery may have completed while the room was being built.
// I/O runs outside the room; only the tick applies results and broadcasts.
func (t *TrackingCoordinator) refreshSOS() {
	if t.recovery.SOS == nil || t.sosRefresh != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.cancelSOSRefresh = cancel
	results := make(chan sosRefreshResult, 1)
	t.sosRefresh = results
	loader, trip := t.recovery.SOS, t.tripInformation.TripId
	go func() {
		states, err := loader.LoadStates(ctx, trip)
		results <- sosRefreshResult{states: states, err: err}
	}()
}

func (t *TrackingCoordinator) drainSOSRefresh(s realtime.Session, now time.Time) {
	if t.sosRefresh == nil {
		return
	}
	select {
	case result := <-t.sosRefresh:
		t.cancelSOSRefresh()
		t.cancelSOSRefresh, t.sosRefresh = nil, nil
		if result.err != nil {
			log.Printf("tracking: refresh SOS: %v", result.err)
			return
		}
		for _, state := range result.states {
			t.applySOS(s, sosResponse.SOSChanged{EventID: uuid.New(), SOS: sosResponse.FromSOS(state, now)}, now)
		}
	default:
	}
}
