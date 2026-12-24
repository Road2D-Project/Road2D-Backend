package controller

import (
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/module/trip/service"
	"net/http"

	"github.com/gin-gonic/gin"
)

var _ = response.MyTripListResponse{}

// HandleListTrips returns trips where the caller currently holds an active seat.
//
// @Summary      List my trips
// @Description  Returns trips where the caller is an active member (leader, admin, or member). Hidden trips are excluded by default; hidden changes only the caller's list. Each item includes myRole, hidden and server-derived timePhase. Left/kicked seats are omitted.
// @Tags         trips
// @Produce      json
// @Security     BearerAuth
// @Param hidden query string false "Personal visibility filter" Enums(exclude,only,include) default(exclude)
// @Param sortBy query string false "Time field; missing schedule dates sort last" Enums(startTime,endTime,createdTime,updatedTime) default(updatedTime)
// @Param sortOrder query string false "Time order" Enums(asc,desc) default(desc)
// @Param q query string false "Phrase in trip name or main route endpoints; case and accent insensitive"
// @Param status query string false "Trip operational status" Enums(planning,locked,active,stay,completed)
// @Param timePhase query string false "Schedule phase" Enums(upcoming,ongoing,past)
// @Param limit query int false "Opt-in page size (1-100); omitted means full list"
// @Param cursor query string false "Cursor returned by preceding page"
// @Failure 400,500 {object} share.ErrorResponse
// @Success      200  {object}  response.MyTripListResponse
// @Failure      401  {object}  share.ErrorResponse
// @Router       /trips [get]
func (ctrl *TripController) HandleListTrips() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		var query request.ListMyTripsRequest
		if !bindTripListQuery(c, &query, true) {
			return
		}
		list, err := service.NewTripListService(repository.NewTripRepository(ctrl.db)).ListMine(c.Request.Context(), user.ID, query)
		if err != nil {
			mapTripListError(c, err)
			return
		}
		ctrl.writeTripResponse(c, http.StatusOK, list)
	}
}
