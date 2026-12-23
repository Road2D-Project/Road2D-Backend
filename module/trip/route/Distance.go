package route

import (
	"context"

	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LoadDistances sums stored bike snapshots for consecutive stops of each main
// branch, in meters. Missing hops contribute zero. Drafts, subbranches and
// historical travels outside the current route never contribute.
func LoadDistances(ctx context.Context, db *gorm.DB, ids []uuid.UUID) (map[uuid.UUID]float64, error) {
	result := make(map[uuid.UUID]float64, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	var rows []struct {
		TripID    uuid.UUID
		DistanceM float64
	}
	err := db.WithContext(ctx).Raw(`WITH main AS (
 SELECT DISTINCT ON (trip_id) id, trip_id FROM trip_branches
 WHERE trip_id IN ? AND NOT is_draft
 AND split_from_destination_id IS NULL AND merge_to_destination_id IS NULL
 ORDER BY trip_id, created_at, id
 ), hops AS (
 SELECT main.trip_id, bd.destination_id AS from_id,
 LEAD(bd.destination_id) OVER (PARTITION BY main.id ORDER BY bd.order_in_branch, bd.id) AS to_id
 FROM main JOIN branch_destinations bd ON bd.trip_branch_id = main.id
 ) SELECT hops.trip_id, COALESCE(SUM(tr.distance_m), 0) AS distance_m
 FROM hops LEFT JOIN travels tr ON tr.trip_id = hops.trip_id
 AND tr.from_destination_id = hops.from_id AND tr.to_destination_id = hops.to_id AND tr.vehicle = ?
 GROUP BY hops.trip_id`, ids, enum.BIKE).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.TripID] = row.DistanceM
	}
	return result, nil
}
