package tracking

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	sosModel "Road-To-Destination-BE/module/tracking/sos/model"
	sosResponse "Road-To-Destination-BE/module/tracking/sos/model/response"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

func TestSOSStateRejectsClientSpoofAndStaleEventsWithoutChangingDriveStatus(t *testing.T) {
	coord, session, p := deviationFixture(nil)
	coord.tripInformation.TripId = uuid.New()
	p.DriveStatus, p.ConnectionStatus = enum.DEVIATED, enum.DISCONNECTED
	now := time.Now().UTC()
	state := sosResponse.SOSResponse{ID: uuid.New(), TripID: coord.tripInformation.TripId, UserID: p.UserID,
		SOSType: enum.SOSTypeBreakdown, Version: 1, StartAt: now, EndAt: now.Add(time.Minute), Status: sosModel.StatusActive}
	change := sosResponse.SOSChanged{EventID: uuid.New(), SOS: state}
	payload, _ := json.Marshal(change)
	coord.OnMessage(session, p.UserID, "sos.changed", payload)
	if len(coord.sosStates) != 0 {
		t.Fatal("client injected server SOS event")
	}
	coord.OnServerEvent(session, "sos.changed", payload)
	if len(coord.activeSOS(now)) != 1 || p.DriveStatus != enum.DEVIATED || p.ConnectionStatus != enum.DISCONNECTED {
		t.Fatal("SOS changed independent rider state")
	}
	before := len(session.broadcasts)
	coord.OnServerEvent(session, "sos.changed", payload)
	if len(session.broadcasts) != before {
		t.Fatal("duplicate event broadcast twice")
	}
	closed := now.Add(time.Second)
	change.SOS.Version, change.SOS.Status, change.SOS.ClosedAt, change.SOS.CloseReason = 2, sosModel.StatusResolved, &closed, sosModel.StatusResolved
	coord.applySOS(session, change, closed)
	coord.OnServerEvent(session, "sos.changed", payload)
	if len(coord.activeSOS(closed)) != 0 || coord.sosStates[p.UserID].Version != 2 {
		t.Fatal("late create resurrected resolved SOS")
	}
	checkpoint := coord.captureCheckpoint(closed)
	*coord.sosStates[p.UserID].ClosedAt = closed.Add(time.Hour)
	if !checkpoint.SOS[p.UserID].ClosedAt.Equal(closed) {
		t.Fatal("checkpoint aliases mutable SOS state")
	}
	coord.sosStates = nil
	coord.restoreCheckpoint(checkpoint)
	if coord.sosStates[p.UserID].Version != 2 {
		t.Fatal("SOS marker lost on recovery")
	}
	defer coord.progresses[p.UserID].StopSnap()
}

func TestSOSExpiresOnceAndNeverReappearsInSnapshot(t *testing.T) {
	coord, session, p := deviationFixture(nil)
	coord.tripInformation.TripId = uuid.New()
	now := time.Now().UTC()
	state := sosResponse.SOSResponse{ID: uuid.New(), TripID: coord.tripInformation.TripId, UserID: p.UserID,
		SOSType: enum.SOSTypeAccident, Version: 3, StartAt: now.Add(-time.Minute), EndAt: now.Add(-time.Second), Status: sosModel.StatusActive}
	coord.sosStates = map[uuid.UUID]sosResponse.SOSResponse{p.UserID: state}
	coord.expireSOS(session, now)
	coord.expireSOS(session, now.Add(time.Second))
	if len(session.broadcasts) != 1 || coord.sosStates[p.UserID].Status != sosModel.StatusExpired || len(coord.activeSOS(now)) != 0 {
		t.Fatal("SOS expiry did not converge")
	}
	snapshotSession := &capturedSnapshots{}
	coord.sendSnapshot(snapshotSession, p.UserID)
	if snapshotSession.snapshot.SOS == nil || len(snapshotSession.snapshot.SOS) != 0 {
		t.Fatal("expired SOS leaked into snapshot")
	}
	coord.sosStates = nil
	coord.applySOS(session, sosResponse.SOSChanged{EventID: uuid.New(), SOS: state}, now)
	if coord.sosStates[p.UserID].Status != sosModel.StatusExpired {
		t.Fatal("delayed active payload revived expired signal")
	}
}

type delayedSOSLoader struct {
	started, release chan struct{}
	states           []sosModel.SOS
}

func (l *delayedSOSLoader) LoadStates(ctx context.Context, _ uuid.UUID) ([]sosModel.SOS, error) {
	close(l.started)
	select {
	case <-l.release:
		return l.states, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestSOSRefreshRunsOutsideRoomAndCannotOverwriteNewerEvent(t *testing.T) {
	coord, session, p := deviationFixture(nil)
	coord.tripInformation.TripId = uuid.New()
	now := time.Now().UTC()
	row := sosModel.SOS{Base: utils.Base{ID: uuid.New()}, TripID: coord.tripInformation.TripId, UserID: p.UserID,
		SOSType: enum.SOSTypeHealth, Version: 1, StartAt: now, EndAt: now.Add(time.Minute)}
	loader := &delayedSOSLoader{started: make(chan struct{}), release: make(chan struct{}), states: []sosModel.SOS{row}}
	coord.recovery.SOS = loader
	coord.refreshSOS()
	select {
	case <-loader.started:
	case <-time.After(time.Second):
		t.Fatal("refresh blocked room")
	}
	newer := sosResponse.FromSOS(row, now)
	newer.Version, newer.Status = 2, sosModel.StatusResolved
	coord.applySOS(session, sosResponse.SOSChanged{SOS: newer}, now)
	close(loader.release)
	select {
	case result := <-coord.sosRefresh:
		ready := make(chan sosRefreshResult, 1)
		ready <- result
		coord.sosRefresh = ready
	case <-time.After(time.Second):
		t.Fatal("refresh did not finish")
	}
	coord.drainSOSRefresh(session, now)
	if coord.sosStates[p.UserID].Version != 2 || len(coord.activeSOS(now)) != 0 {
		t.Fatal("refresh undid a newer server event")
	}
}
