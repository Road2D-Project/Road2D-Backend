package repository

import (
	"context"
	"encoding/json"
	"errors"

	"Road-To-Destination-BE/module/share/outbox"
	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/service"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SOSRepository struct{ db *gorm.DB }

func NewSOSRepository(db *gorm.DB) *SOSRepository { return &SOSRepository{db: db} }

func (r *SOSRepository) Transaction(ctx context.Context, run func(service.SOSStore) error) error {
	if r.db == nil {
		return outbox.ErrUnavailable
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return run(NewSOSRepository(tx)) })
}

// All mutations lock trip, then membership, then signal, matching trip deletion.
// The trip lock serializes version allocation and replacement even on two servers.
func (r *SOSRepository) LockMemberTrip(ctx context.Context, actor, tripID uuid.UUID) (enum.TripStatus, error) {
	var trip tripModel.Trip
	err := r.db.WithContext(ctx).Select("id", "status").Clauses(clause.Locking{Strength: "UPDATE"}).First(&trip, "id = ?", tripID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, service.ErrTripNotFound
	}
	if err != nil {
		return 0, err
	}
	var member tripModel.TripMember
	err = r.db.WithContext(ctx).Select("id").Clauses(clause.Locking{Strength: "SHARE"}).
		Where("trip_id = ? AND user_id = ? AND status = ?", tripID, actor, enum.MembershipActive).First(&member).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, service.ErrForbidden
	}
	return trip.Status, err
}

func (r *SOSRepository) FindByOperation(ctx context.Context, trip, user, operation uuid.UUID) (*model.SOS, error) {
	var row model.SOS
	err := r.db.WithContext(ctx).Where("trip_id = ? AND user_id = ? AND client_message_id = ?", trip, user, operation).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}

func (r *SOSRepository) Latest(ctx context.Context, trip, user uuid.UUID) (*model.SOS, error) {
	var row model.SOS
	err := r.db.WithContext(ctx).Where("trip_id = ? AND user_id = ?", trip, user).Order("version DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}

func (r *SOSRepository) FindByID(ctx context.Context, trip, id uuid.UUID) (*model.SOS, error) {
	var row model.SOS
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("trip_id = ? AND id = ?", trip, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, service.ErrNotFound
	}
	return &row, err
}

func (r *SOSRepository) Create(ctx context.Context, row *model.SOS) error {
	return r.db.WithContext(ctx).Omit("Trip", "User").Create(row).Error
}

func (r *SOSRepository) Save(ctx context.Context, row *model.SOS) error {
	return r.db.WithContext(ctx).Model(&model.SOS{}).Where("id = ?", row.ID).Updates(map[string]any{
		"version": row.Version, "end_at": row.EndAt, "closed_at": row.ClosedAt, "close_reason": row.CloseReason,
	}).Error
}

func (r *SOSRepository) AppendEvent(ctx context.Context, row model.SOS) error {
	payload, err := json.Marshal(model.Change{TripID: row.TripID, UserID: row.UserID})
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Create(&outbox.Event{Type: model.EventChanged, AggregateID: row.ID, Payload: payload}).Error
}
