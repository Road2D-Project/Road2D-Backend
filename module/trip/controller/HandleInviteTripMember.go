package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/trip/model/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

var _ = response.TripMemberResponse{}

// HandleInviteTripMember names a user to add. Friend checks apply when the
// trip is created, not on this later invite. A leader or admin invite waits
// for the invitee. A member invite needs staff approval, then invitee consent.
//
// @Summary      Invite a user to a trip
// @Description  Planning trips only. Any active member may invite by user id. Leader/admin invites are invited; member suggestions are pending. Staff approval changes a suggestion to invited, then the invitee must accept. Pending/invited rows do not reserve seats. Accepted-friend checks apply on trip create only.
// @Tags         trips
// @Produce      json
// @Security     BearerAuth
// @Param        tripId  path      string  true  "Trip UUID"  format(uuid)
// @Param        userId  path      string  true  "User UUID"  format(uuid)
// @Success      200     {object}  response.TripMemberResponse
// @Failure      400     {object}  share.ErrorResponse
// @Failure      401     {object}  share.ErrorResponse
// @Failure      403     {object}  share.ErrorResponse
// @Failure      404     {object}  share.ErrorResponse
// @Failure      409     {object}  share.ErrorResponse
// @Failure 503 {object} share.ErrorResponse "Profile image lookup or signing unavailable"
// @Router       /trips/{tripId}/invite/{userId} [post]
func (ctrl *TripController) HandleInviteTripMember() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		tripID, ok := parseTripID(c)
		if !ok {
			return
		}
		targetID, ok := parseUserID(c)
		if !ok {
			return
		}
		created, err := ctrl.inviteTripMemberService().Invite(c.Request.Context(), targetID, tripID, user.ID, user.Username)
		if err != nil {
			mapTripError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, created, ctrl.avatars)
	}
}
