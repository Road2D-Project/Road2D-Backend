package repository

import (
	"context"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

// This single-row conditional update rechecks membership atomically even when
// the caller leaves or is removed after the HTTP authorization middleware.
func (r *TripRepository) SetTripHidden(ctx context.Context, userID, tripID uuid.UUID, hidden bool) error {
	result := r.db.WithContext(ctx).Model(&model.TripMember{}).
		Where("user_id = ? AND trip_id = ? AND status = ?", userID, tripID, enum.MembershipActive).
		Update("hidden", hidden)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrUserNotTripMember
	}
	return nil
}
