package service

import (
	"context"
	"time"

	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"Road-To-Destination-BE/module/tracking/sos/model/response"

	"github.com/google/uuid"
)

func (s *SOSService) Create(ctx context.Context, actor, trip uuid.UUID, req request.CreateSOSRequest) (*response.SOSResponse, bool, error) {
	if actor == uuid.Nil {
		return nil, false, ErrForbidden
	}
	if trip == uuid.Nil || req.ClientMessageID == uuid.Nil {
		return nil, false, ErrInvalidInput
	}
	duration, err := s.policy.duration(req.SOSType, req.DurationSeconds)
	if err != nil {
		return nil, false, err
	}
	var result model.SOS
	created := false
	err = s.transaction(ctx, func(store SOSStore) error {
		status, err := store.LockMemberTrip(ctx, actor, trip)
		if err != nil {
			return err
		}
		existing, err := store.FindByOperation(ctx, trip, actor, req.ClientMessageID)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.SOSType != req.SOSType || existing.InitialDuration != int(duration/time.Second) {
				return ErrIdempotencyConflict
			}
			result = *existing
			return nil
		}
		if !running(status) {
			return ErrTripNotRunning
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		latest, err := store.Latest(ctx, trip, actor)
		if err != nil {
			return err
		}
		version := int64(1)
		if latest != nil {
			version = latest.Version + 1
			if latest.ClosedAt == nil {
				latest.CloseReason, latest.ClosedAt = model.StatusReplaced, &now
				if !now.Before(latest.EndAt) {
					latest.CloseReason, latest.ClosedAt = model.StatusExpired, &latest.EndAt
				}
				if err := store.Save(ctx, latest); err != nil {
					return err
				}
			}
		}
		result = model.SOS{TripID: trip, UserID: actor, ClientMessageID: req.ClientMessageID,
			SOSType: req.SOSType, InitialDuration: int(duration / time.Second), Version: version,
			StartAt: now, EndAt: now.Add(duration)}
		if err := store.Create(ctx, &result); err != nil {
			return err
		}
		if err := store.AppendEvent(ctx, result); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	out := response.FromSOS(result, s.now().UTC())
	return &out, created, nil
}
