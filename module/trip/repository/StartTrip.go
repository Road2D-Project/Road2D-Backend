package repository

import (
	"context"
	"errors"
	"time"

	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StartTrip locks the roster's trip and then its users in a stable order.
// Competing starts sharing any member serialize before checking other trips.
func (r *TripRepository) StartTrip(ctx context.Context, id uuid.UUID) error {
	if r == nil || r.db == nil {
		return ErrInternalServerError
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var trip model.Trip
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&trip, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTripNotFound
			}
			return err
		}
		switch trip.Status {
		case enum.TripPlanning:
		case enum.TripCompleted:
			return ErrTripAlreadyCompleted
		default:
			return ErrTripCannotActivate
		}
		var users []authModel.User
		members := tx.Model(&model.TripMember{}).Select("user_id").Where("trip_id = ? AND status = ?", id, enum.MembershipActive)
		if err := tx.Select("id").Where("id IN (?)", members).Order("id ASC").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&users).Error; err != nil {
			return err
		}
		var conflicts int64
		if err := tx.Table("trip_members AS own").Joins("JOIN trip_members AS other ON other.user_id = own.user_id AND other.status = ? AND other.trip_id <> own.trip_id", enum.MembershipActive).
			Joins("JOIN trips AS other_trip ON other_trip.id = other.trip_id").
			Where("own.trip_id = ? AND own.status = ? AND other_trip.status IN ?", id, enum.MembershipActive, []enum.TripStatus{enum.TripActive, enum.TripStay}).
			Count(&conflicts).Error; err != nil {
			return err
		}
		if conflicts > 0 {
			return ErrMemberAlreadyOnActiveTrip
		}
		return tx.Model(&model.Trip{}).Where("id = ?", id).Updates(map[string]any{"status": enum.TripActive, "updated_at": time.Now()}).Error
	})
}
