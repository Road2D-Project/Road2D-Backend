package service

import (
	"context"
	"math"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

func (s *PlanningService) CreateDestination(ctx context.Context, actorID uuid.UUID, req request.CreateDestinationRequest) (*response.CreateDestinationResponse, error) {
	name := utils.Santize(req.Name)
	if name == "" || len([]rune(name)) > 255 || req.Lat == nil || req.Lng == nil ||
		math.IsNaN(*req.Lat) || math.IsInf(*req.Lat, 0) || *req.Lat < -90 || *req.Lat > 90 ||
		math.IsNaN(*req.Lng) || math.IsInf(*req.Lng, 0) || *req.Lng < -180 || *req.Lng > 180 {
		return nil, repository.ErrInvalidDestination
	}
	var result *response.CreateDestinationResponse
	err := s.mutateTrip(ctx, actorID, req.TripID, false, func(store PlanningStore, _ enum.TripRole) error {
		pin := &model.Destination{
			CreatedByUserID: &actorID,
			Name:            name,
			Lat:             *req.Lat,
			Lng:             *req.Lng,
			ArriveTime:      req.ArriveTime,
			StayOverTime:    req.StayOverTime,
			Status:          enum.Editing,
		}
		if err := store.CreateDestination(ctx, pin); err != nil {
			return err
		}
		if _, err := NewTripBranchService(store, store).AddDraftDestination(ctx, req.TripID, pin.ID); err != nil {
			return err
		}
		result = &response.CreateDestinationResponse{DestinationId: pin.ID}
		return nil
	})
	return result, err
}
