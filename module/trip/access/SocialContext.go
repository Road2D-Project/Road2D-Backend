// Package access exposes permission-scoped Trip queries to other domains.
package access

import (
	"Road-To-Destination-BE/module/trip/route"
	"context"
	"errors"
	"time"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrContextNotFound = errors.New("trip or catalog context not found")
var ErrRecruitmentClosed = errors.New("trip is not open for recruitment")

type Reader struct{ db *gorm.DB }
type TripCard struct {
	TotalDistance       float64
	StartTime, EndTime  *time.Time
	Note                string
	Visibility          bool
	MemberLimit         int
	ActiveMemberCount   int
	ViewerIsParticipant bool
	Origin, Destination *route.Endpoint `gorm:"-"`

	ID     uuid.UUID
	Name   string
	Status enum.TripStatus
}
type CatalogCard struct {
	ID   uuid.UUID
	Name string
	Lat  float64
	Lng  float64
}

func NewReader(db *gorm.DB) *Reader { return &Reader{db: db} }

// LockAttachment serializes a new Social link with Trip membership/deletion.
// Only an active member may attach a Trip, even when the Trip is discoverable.
func (r *Reader) LockAttachment(ctx context.Context, actor, id uuid.UUID) error {
	if actor == uuid.Nil || id == uuid.Nil {
		return ErrContextNotFound
	}
	var trip model.Trip
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&trip, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrContextNotFound
	}
	if err != nil {
		return err
	}
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.TripMember{}).Where("trip_id = ? AND user_id = ? AND status = ?", id, actor, enum.MembershipActive).Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrContextNotFound
	}
	return nil
}

func (r *Reader) ReadTrips(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) ([]TripCard, error) {
	rows := []TripCard{}
	if viewer == uuid.Nil {
		return nil, ErrContextNotFound
	}
	if len(ids) == 0 {
		return rows, nil
	}
	err := r.db.WithContext(ctx).Model(&model.Trip{}).Select(`trips.id, trips.name, trips.status, trips.total_distance, trips.start_time, trips.end_time, trips.note, trips.visibility, trips.member_limit,
 (SELECT COUNT(*) FROM trip_members m WHERE m.trip_id=trips.id AND m.status='active') AS active_member_count,
 EXISTS(SELECT 1 FROM trip_members m WHERE m.trip_id=trips.id AND m.user_id=? AND m.status='active') AS viewer_is_participant`, viewer).Where("trips.id IN ?", ids).
		Where(`trips.visibility OR EXISTS (SELECT 1 FROM trip_members m WHERE m.trip_id = trips.id AND m.user_id = ? AND m.status = 'active')`, viewer).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	endpoints, err := route.LoadEndpoints(ctx, r.db, ids)
	if err != nil {
		return nil, err
	}
	distances, err := route.LoadDistances(ctx, r.db, ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].TotalDistance = distances[rows[i].ID]
		rows[i].Origin = endpoints[rows[i].ID].Origin
		rows[i].Destination = endpoints[rows[i].ID].Destination
	}
	return rows, nil
}

func (r *Reader) LockCatalogLocation(ctx context.Context, id uuid.UUID) error {
	var location model.Location
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ? AND is_verified = TRUE", id).First(&location).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrContextNotFound
	}
	return err
}

func (r *Reader) ReadLocations(ctx context.Context, ids []uuid.UUID) ([]CatalogCard, error) {
	rows := []CatalogCard{}
	if len(ids) == 0 {
		return rows, nil
	}
	err := r.db.WithContext(ctx).Model(&model.Location{}).Select("id, name, lat, lng").Where("id IN ? AND is_verified = TRUE", ids).Scan(&rows).Error
	return rows, err
}

// LockRecruitment validates an active poster and current public seat availability.
func (r *Reader) LockRecruitment(ctx context.Context, actor, id uuid.UUID) error {
	if err := r.LockAttachment(ctx, actor, id); err != nil {
		return err
	}
	var trip model.Trip
	if err := r.db.WithContext(ctx).First(&trip, "id=?", id).Error; err != nil {
		return err
	}
	if !trip.Visibility || trip.Status != enum.TripPlanning || trip.MemberLimit <= 0 {
		return ErrRecruitmentClosed
	}
	var active int64
	if err := r.db.WithContext(ctx).Model(&model.TripMember{}).Where("trip_id=? AND status='active'", id).Count(&active).Error; err != nil {
		return err
	}
	if active >= int64(trip.MemberLimit) {
		return ErrRecruitmentClosed
	}
	return nil
}
