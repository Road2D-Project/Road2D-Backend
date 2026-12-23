// Package route exposes the main route's endpoints to Trip and Social reads.
package route

import (
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Endpoint struct {
	DestinationID uuid.UUID  `json:"destinationId" swaggertype:"string" format:"uuid"`
	LocationID    *uuid.UUID `json:"locationId,omitempty" swaggertype:"string" format:"uuid"`
	Name          string     `json:"name"`
	Lat           float64    `json:"lat"`
	Lng           float64    `json:"lng"`
}

type Endpoints struct{ Origin, Destination *Endpoint }

// LoadEndpoints is batched and uses the caller's read snapshot. The main branch
// has no split/merge anchors; draft pins and subbranches never determine it.
func LoadEndpoints(ctx context.Context, db *gorm.DB, ids []uuid.UUID) (map[uuid.UUID]Endpoints, error) {
	result := map[uuid.UUID]Endpoints{}
	if len(ids) == 0 {
		return result, nil
	}
	var rows []struct {
		TripID              uuid.UUID
		DestinationID       uuid.UUID
		LocationID          *uuid.UUID
		Name                string
		Lat, Lng            float64
		FirstRank, LastRank int
	}
	bound := db.WithContext(ctx)
	err := bound.Table("(?) AS ranked", rankedEndpoints(bound, ids)).
		Where("first_rank = 1 OR last_rank = 1").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		endpoint := &Endpoint{DestinationID: row.DestinationID, LocationID: row.LocationID, Name: row.Name, Lat: row.Lat, Lng: row.Lng}
		pair := result[row.TripID]
		if row.FirstRank == 1 {
			pair.Origin = endpoint
		}
		if row.LastRank == 1 {
			pair.Destination = endpoint
		}
		result[row.TripID] = pair
	}
	return result, nil
}

// rankedEndpoints is shared by display and search; middle stops, drafts, and
// subbranches can never become searchable endpoints through a different query.
func rankedEndpoints(db *gorm.DB, ids []uuid.UUID) *gorm.DB {
	main := db.Session(&gorm.Session{NewDB: true}).Table("trip_branches").
		Select("DISTINCT ON (trip_id) id, trip_id").
		Where("NOT is_draft AND split_from_destination_id IS NULL AND merge_to_destination_id IS NULL").
		Order("trip_id, created_at, id")
	if len(ids) > 0 {
		main = main.Where("trip_id IN ?", ids)
	}
	return db.Session(&gorm.Session{NewDB: true}).Table("(?) AS main", main).
		Select(`main.trip_id, d.id AS destination_id, d.location_id, d.name, d.lat, d.lng,
 ROW_NUMBER() OVER (PARTITION BY main.id ORDER BY bd.order_in_branch, bd.id) AS first_rank,
 ROW_NUMBER() OVER (PARTITION BY main.id ORDER BY bd.order_in_branch DESC, bd.id DESC) AS last_rank`).
		Joins("JOIN branch_destinations bd ON bd.trip_branch_id = main.id").
		Joins("JOIN destinations d ON d.id = bd.destination_id")
}
