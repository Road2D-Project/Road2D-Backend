package controller

import (
	"Road-To-Destination-BE/module/trip/model"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/module/trip/service"
	"github.com/gin-gonic/gin"
)

var _ = response.TripPreferencesResponse{}

// HandleUpdateTripPreferences changes only the caller's personal My Trips visibility.
// @Summary Hide or unhide a trip in my trips
// @Description Active members of any role can hide/unhide their own trip entry. Membership, trip visibility and conversation access are unchanged.
// @Tags trips
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param tripId path string true "Trip UUID" format(uuid)
// @Param body body request.UpdateTripPreferencesRequest true "Explicit hidden true or false"
// @Success 200 {object} response.TripPreferencesResponse
// @Failure 400,401,403,500 {object} share.ErrorResponse
// @Router /trips/{tripId}/preferences [patch]
func (ctrl *TripController) HandleUpdateTripPreferences() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor := currentUserOrAbort(c)
		if actor == nil {
			return
		}
		id, ok := parseTripID(c)
		if !ok {
			return
		}
		var in request.UpdateTripPreferencesRequest
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&in); err != nil {
			jsonError(c, http.StatusBadRequest, "invalid trip preferences")
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			jsonError(c, http.StatusBadRequest, "invalid trip preferences")
			return
		}
		if in.Hidden == nil {
			jsonError(c, http.StatusBadRequest, "hidden must be true or false")
			return
		}
		out, err := service.NewTripPreferencesService(repository.NewTripRepository(ctrl.db)).SetHidden(c.Request.Context(), actor.ID, id, in)
		if err != nil {
			mapTripListError(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.JSON(http.StatusOK, out)
	}
}

func mapTripListError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrInvalidTripListQuery), errors.Is(err, repository.ErrNoTripMemberUpdate):
		jsonError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, repository.ErrUserNotTripMember):
		jsonError(c, http.StatusForbidden, err.Error())
	default:
		jsonError(c, http.StatusInternalServerError, "could not update or list personal trips")
	}
}
