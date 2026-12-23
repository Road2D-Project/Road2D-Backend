package repository

import (
	"context"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/route"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func loadTripDistance(ctx context.Context, db *gorm.DB, trip *model.Trip) error {
	distances, err := route.LoadDistances(ctx, db, []uuid.UUID{trip.ID})
	if err != nil {
		return err
	}
	trip.TotalDistance = distances[trip.ID]
	return nil
}
