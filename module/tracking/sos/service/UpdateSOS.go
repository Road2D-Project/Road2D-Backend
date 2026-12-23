package service

import (
	"context"
	"time"

	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"Road-To-Destination-BE/module/tracking/sos/model/response"

	"github.com/google/uuid"
)

func (s *SOSService) Update(ctx context.Context, actor, trip, id uuid.UUID, req request.UpdateSOSRequest) (*response.SOSResponse, error) {
	if actor == uuid.Nil {
		return nil, ErrForbidden
	}
	if req.ExpectedVersion < 1 || (req.Action != "resolve" && req.Action != "extend") || req.Action == "resolve" && req.DurationSeconds != nil {
		return nil, ErrInvalidInput
	}
	var result model.SOS
	err := s.transaction(ctx, func(store SOSStore) error {
		status, err := store.LockMemberTrip(ctx, actor, trip)
		if err != nil {
			return err
		}
		row, err := store.FindByID(ctx, trip, id)
		if err != nil {
			return err
		}
		if row.UserID != actor {
			return ErrForbidden
		}
		if row.ClosedAt != nil && row.CloseReason == model.StatusResolved && req.Action == "resolve" {
			result = *row
			return nil
		}
		if row.Version != req.ExpectedVersion {
			return ErrConflict
		}
		if row.ClosedAt != nil {
			return ErrNotActive
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		if req.Action == "resolve" {
			row.ClosedAt, row.CloseReason = &now, model.StatusResolved
		} else {
			if !running(status) {
				return ErrTripNotRunning
			}
			if !now.Before(row.EndAt) {
				return ErrNotActive
			}
			duration, err := s.policy.duration(row.SOSType, req.DurationSeconds)
			if err != nil {
				return err
			}
			end := row.EndAt.Add(duration)
			if end.After(now.Add(time.Duration(s.policy.MaxSeconds) * time.Second)) {
				return ErrInvalidInput
			}
			row.EndAt = end
		}
		latest, err := store.Latest(ctx, trip, actor)
		if err != nil {
			return err
		}
		row.Version = latest.Version + 1
		if err := store.Save(ctx, row); err != nil {
			return err
		}
		if err := store.AppendEvent(ctx, *row); err != nil {
			return err
		}
		result = *row
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := response.FromSOS(result, s.now().UTC())
	return &out, nil
}
