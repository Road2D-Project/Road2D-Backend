package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"Road-To-Destination-BE/module/tracking/sos/service"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (r *SOSRepository) ListForMember(ctx context.Context, actor, trip uuid.UUID, query request.ListSOSRequest, now time.Time) ([]model.SOS, error) {
	rows := make([]model.SOS, 0)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target tripModel.Trip
		if err := tx.Select("id").First(&target, "id = ?", trip).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return service.ErrTripNotFound
		} else if err != nil {
			return err
		}
		var members int64
		if err := tx.Model(&tripModel.TripMember{}).Where("trip_id = ? AND user_id = ? AND status = ?", trip, actor, enum.MembershipActive).Count(&members).Error; err != nil {
			return err
		}
		if members == 0 {
			return service.ErrForbidden
		}
		selection := tx.Where("trip_id = ?", trip)
		switch query.Status {
		case model.StatusActive:
			selection = selection.Where("closed_at IS NULL AND end_at > ?", now)
		case model.StatusExpired:
			selection = selection.Where("close_reason = ? OR (closed_at IS NULL AND end_at <= ?)", model.StatusExpired, now)
		case model.StatusResolved, model.StatusReplaced:
			selection = selection.Where("close_reason = ?", query.Status)
		}
		return selection.Order("start_at DESC, id DESC").Limit(query.Limit).Offset(query.Offset).Find(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return rows, err
}

// LoadStates includes resolved/expired markers so replay cannot resurrect older
// active state. Only current trip members are included in live room state.
func (r *SOSRepository) LoadStates(ctx context.Context, trip uuid.UUID) ([]model.SOS, error) {
	rows := make([]model.SOS, 0)
	err := r.db.WithContext(ctx).Raw(`SELECT DISTINCT ON (s.user_id) s.* FROM tracking_sos s
 JOIN trip_members m ON m.trip_id = s.trip_id AND m.user_id = s.user_id AND m.status = ?
 WHERE s.trip_id = ? ORDER BY s.user_id, s.version DESC`, enum.MembershipActive, trip).Scan(&rows).Error
	return rows, err
}

func (r *SOSRepository) LatestForDelivery(ctx context.Context, trip, user uuid.UUID) (*model.SOS, error) {
	var row model.SOS
	err := r.db.WithContext(ctx).Where("trip_id = ? AND user_id = ?", trip, user).
		Where(`EXISTS (SELECT 1 FROM trip_members m WHERE m.trip_id = tracking_sos.trip_id AND m.user_id = tracking_sos.user_id AND m.status = ?)`, enum.MembershipActive).
		Order("version DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
