package controller

import (
	"net/http"

	"Road-To-Destination-BE/module/trip/model/request"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HandleCreateDestination creates a custom map pin in the trip's draft inbox.
//
// @Summary      Create custom destination
// @Description  Creates an editing pin from name and lat/lng without a catalog location, and adds it to the planning trip's draft atomically. Requires active membership.
// @Tags         planning
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body  request.CreateDestinationRequest  true  "Trip and custom map pin"
// @Success      201  {object}  response.CreateDestinationResponse
// @Failure      400  {object}  share.ErrorResponse
// @Failure      401  {object}  share.ErrorResponse
// @Failure      403  {object}  share.ErrorResponse
// @Failure      404  {object}  share.ErrorResponse
// @Router       /planning/destination [post]
func (ctrl *TripController) HandleCreateDestination() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		var req request.CreateDestinationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			jsonBindError(c, err)
			return
		}
		created, err := ctrl.planningService().CreateDestination(c.Request.Context(), user.ID, req)
		if err != nil {
			mapTripError(c, err)
			return
		}
		destinationCacheKeys(c, []uuid.UUID{req.TripID})
		c.JSON(http.StatusCreated, created)
	}
}
