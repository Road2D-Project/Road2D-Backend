package controller

import (
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var _ = response.CreateDestinationResponse{}

// HandleForkLocation copies a verified location into a new editing destination.
// The new pin keeps that location's coordinates, so later updates cannot move it.
//
// @Summary      Fork location
// @Description  Creates an editing destination from a verified location. lat/lng and the location link are copied from the location. Optional name overrides the location name. With tripId, atomically adds the pin to that planning trip's draft; requires active membership. Without tripId, preserves standalone fork behavior.
// @Tags         planning
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        locationId  path      string                     true  "Location UUID"  format(uuid)
// @Param        body        body      request.ForkLocationRequest  true  "Optional name, arrive time, and stay"
// @Success      201         {object}  response.CreateDestinationResponse
// @Failure      400         {object}  share.ErrorResponse
// @Failure      401         {object}  share.ErrorResponse
// @Failure      403            {object}  share.ErrorResponse
// @Failure      404         {object}  share.ErrorResponse
// @Router       /planning/fork/{locationId} [post]
func (ctrl *TripController) HandleForkLocation() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		locationID, ok := parseLocationID(c)
		if !ok {
			return
		}
		var req request.ForkLocationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			jsonBindError(c, err)
			return
		}
		created, err := ctrl.planningService().ForkLocation(c.Request.Context(), user.ID, locationID, req)
		if err != nil {
			mapTripError(c, err)
			return
		}
		if req.TripID != nil {
			destinationCacheKeys(c, []uuid.UUID{*req.TripID})
		}
		c.JSON(http.StatusCreated, created)
	}
}
