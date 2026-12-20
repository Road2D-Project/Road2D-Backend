package controller

import (
	"Road-To-Destination-BE/module/trip/model/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

var _ = response.TripListResponse{}

// HandleListPublicTrips returns public planning trips that still have room.
// Closed/full trips are omitted from discovery but remain readable by id.
// The invite token is not included.
//
// @Summary      List public trips
// @Description  Authenticated callers can browse public planning trips whose active roster is below memberLimit. Private, closed and full trips are omitted before the result limit. Invite tokens are never returned.
// @Tags         trips
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  response.TripListResponse
// @Failure      401  {object}  share.ErrorResponse
// @Router       /trips/public [get]
func (ctrl *TripController) HandleListPublicTrips() gin.HandlerFunc {
	return func(c *gin.Context) {
		if currentUserOrAbort(c) == nil {
			return
		}
		list, err := ctrl.tripService().ListPublicTrips(c.Request.Context())
		if err != nil {
			mapTripError(c, err)
			return
		}
		ctrl.writeTripResponse(c, http.StatusOK, list)
	}
}
