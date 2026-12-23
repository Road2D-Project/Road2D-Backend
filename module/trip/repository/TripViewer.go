package repository

import (
	"Road-To-Destination-BE/module/trip/route"
	"context"
	"database/sql"
	"gorm.io/gorm"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

// TripViewerRow uses one snapshot for read permission, capacity and membership.
type TripViewerRow struct {
	model.Trip
	Origin             *route.Endpoint `gorm:"-"`
	Destination        *route.Endpoint `gorm:"-"`
	ActiveMemberCount  int
	MyMembershipStatus *enum.MembershipStatus
	MyHidden           *bool
	MyRole             *enum.TripRole
}

func (r *TripRepository) FindTripForViewer(ctx context.Context, tripID, userID uuid.UUID) (*TripViewerRow, error) {
	var row TripViewerRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Raw(`SELECT t.*,
		(SELECT COUNT(*) FROM trip_members m WHERE m.trip_id=t.id AND m.status='active') AS active_member_count,
		me.status AS my_membership_status,
		CASE WHEN me.status='active' THEN me.role END AS my_role,
 CASE WHEN me.status='active' THEN me.hidden END AS my_hidden
		FROM trips t LEFT JOIN trip_members me ON me.trip_id=t.id AND me.user_id=?
		WHERE t.id=? AND (t.visibility OR me.status='active')`, userID, tripID).Scan(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrTripNotFound
		}
		endpoints, err := route.LoadEndpoints(ctx, tx, []uuid.UUID{tripID})
		if err != nil {
			return err
		}
		row.Origin, row.Destination = endpoints[tripID].Origin, endpoints[tripID].Destination
		return loadTripDistance(ctx, tx, &row.Trip)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	return &row, nil
}
