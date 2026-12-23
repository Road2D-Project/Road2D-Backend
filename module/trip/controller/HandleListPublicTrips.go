package controller

import (
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/module/trip/service"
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
// @Param q query string false "Vietnamese phrase in trip name or main-route origin/destination; case/accent/whitespace insensitive, max 256 normalized characters. Empty means normal listing. Filtered before limit; middle stops are excluded."
// @Param sortBy query string false "Time field; missing dates sort last" Enums(startTime,endTime,createdTime,updatedTime) default(updatedTime)
// @Param sortOrder query string false "Time order" Enums(asc,desc) default(desc)
// @Failure 400,500 {object} share.ErrorResponse
// @Success      200  {object}  response.TripListResponse
// @Failure      401  {object}  share.ErrorResponse
// @Router       /trips/public [get]
func (ctrl *TripController) HandleListPublicTrips() gin.HandlerFunc {
	return func(c *gin.Context) {
		if currentUserOrAbort(c) == nil {
			return
		}
		var query request.ListPublicTripsRequest
		if !bindTripListQuery(c, &query, false) {
			return
		}
		list, err := service.NewTripListService(repository.NewTripRepository(ctrl.db)).ListPublic(c.Request.Context(), query)
		if err != nil {
			mapTripListError(c, err)
			return
		}
		ctrl.writeTripResponse(c, http.StatusOK, list)
	}
}
