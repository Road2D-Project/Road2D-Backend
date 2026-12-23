package repository

import (
	"context"
	"database/sql"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/route"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ListTrips is the single query implementation for discovery and personal lists.
// Each scope applies its own mandatory visibility rules before ordering/limiting.
func (r *TripRepository) ListTrips(ctx context.Context, in model.TripListQuery) ([]TripListRow, error) {
	query, err := in.Normalize()
	if err != nil {
		return nil, err
	}
	var rows []TripListRow
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		rows, err = listTrips(tx, query)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return rows, err
}

func listTrips(db *gorm.DB, query model.TripListQuery) ([]TripListRow, error) {
	selection := db.Table("trips").Select("trips.*")
	switch query.Scope {
	case model.MyTripsScope:
		selection = selection.
			Select("trips.*, membership.role AS member_role, membership.hidden AS member_hidden").
			Joins("JOIN trip_members membership ON membership.trip_id = trips.id").
			Where("membership.user_id = ? AND membership.status = ?", query.UserID, enum.MembershipActive)
		if query.Hidden != "include" {
			selection = selection.Where("membership.hidden = ?", query.Hidden == "only")
		}
	case model.PublicTripsScope:
		selection = selection.Where("trips.visibility = ?", true).
			Where("trips.status = ?", enum.TripPlanning).
			Where("(SELECT COUNT(*) FROM trip_members m WHERE m.trip_id = trips.id AND m.status = ?) < trips.member_limit", enum.MembershipActive).
			Limit(query.Limit)
		if query.Search != "" {
			selection = selection.Where("trips.id IN (?) OR trips.id IN (?)", route.MatchingTripNames(db, query.Search), route.MatchingTripEndpoints(db, query.Search))
		}
	}
	// Only fixed identifiers and directions enter ORDER BY.
	columns := map[string]string{
		"startTime": "trips.start_time", "endTime": "trips.end_time",
		"createdTime": "trips.created_at", "updatedTime": "trips.updated_at",
	}
	direction := "DESC"
	if query.SortOrder == "asc" {
		direction = "ASC"
	}
	rows := make([]TripListRow, 0)
	err := selection.Order(columns[query.SortBy] + " " + direction + " NULLS LAST").
		Order("trips.id " + direction).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i := range rows {
		ids[i] = rows[i].Trip.ID
	}
	distances, err := route.LoadDistances(db.Statement.Context, db, ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Trip.TotalDistance = distances[rows[i].Trip.ID]
	}
	if query.Scope == model.PublicTripsScope {
		endpoints, err := route.LoadEndpoints(db.Statement.Context, db, ids)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			rows[i].Origin, rows[i].Destination = endpoints[rows[i].Trip.ID].Origin, endpoints[rows[i].Trip.ID].Destination
		}
	}
	return rows, nil
}
