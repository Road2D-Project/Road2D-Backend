package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/share"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleJoinPublicTrip opens a self-request from public trip discovery.
//
// @Summary      Request to join a public trip
// @Description  No invite token is needed. The trip must be public, planning and have room. Creates a pending request for leader/admin approval. Private or missing trips return 404; closed/full trips or existing membership requests return 409.
// @Tags         trips
// @Accept json
// @Param body body share.JoinRequest false "Optional introduction, at most 500 characters"
// @Produce      json
// @Security     BearerAuth
// @Param        tripId  path      string  true  "Trip UUID" format(uuid)
// @Success      200     {object}  response.TripMemberResponse
// @Failure      400     {object}  share.ErrorResponse
// @Failure      401     {object}  share.ErrorResponse
// @Failure      404     {object}  share.ErrorResponse
// @Failure      409     {object}  share.ErrorResponse
// @Failure 503 {object} share.ErrorResponse "Profile image lookup or signing unavailable"
// @Router       /trips/{tripId}/join [post]
func (ctrl *TripController) HandleJoinPublicTrip() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		tripID, ok := parseTripID(c)
		if !ok {
			return
		}
		message, valid := share.DecodeJoinMessage(c)
		if !valid {
			return
		}
		joined, err := ctrl.joinTripService().JoinPublic(c.Request.Context(), user, tripID, message)
		if err != nil {
			mapTripError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, joined, ctrl.avatars)
	}
}
