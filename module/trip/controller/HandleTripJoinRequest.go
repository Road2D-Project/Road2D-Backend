package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/trip/model/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

var _ = response.TripMemberResponse{}

// HandleTripJoinRequest approves or rejects a pending request. A self-request
// takes a seat; a member suggestion becomes an invitation awaiting consent.
//
// @Summary      Approve or reject a trip join request
// @Description  Planning trips only; current leader/admin role is rechecked in the transaction. action=accept activates a self-request, or changes a member suggestion to invited so the invitee can accept. reject sets rejected. Acceptance fails with 409 if full. Repeated decisions return 409.
// @Tags         trips
// @Produce      json
// @Security     BearerAuth
// @Param        tripId  path      string  true  "Trip UUID"  format(uuid)
// @Param        userId  path      string  true  "Applicant UUID"  format(uuid)
// @Param        action  query     string  true  "accept or reject"  Enums(accept, reject)
// @Success      200     {object}  response.TripMemberResponse
// @Failure      400     {object}  share.ErrorResponse
// @Failure      401     {object}  share.ErrorResponse
// @Failure      403     {object}  share.ErrorResponse
// @Failure      404     {object}  share.ErrorResponse
// @Failure      409     {object}  share.ErrorResponse
// @Failure 503 {object} share.ErrorResponse "Profile image lookup or signing unavailable"
// @Router       /trips/{tripId}/join-requests/{userId} [post]
func (ctrl *TripController) HandleTripJoinRequest() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor := currentUserOrAbort(c)
		if actor == nil {
			return
		}
		tripID, ok := parseTripID(c)
		if !ok {
			return
		}
		userID, ok := parseUserID(c)
		if !ok {
			return
		}
		action, ok := parseAcceptOrReject(c)
		if !ok {
			return
		}
		svc := ctrl.tripJoinRequestService()
		var (
			updated *response.TripMemberResponse
			err     error
		)
		if action == membershipActionAccept {
			updated, err = svc.Accept(c.Request.Context(), actor.ID, userID, tripID)
		} else {
			updated, err = svc.Reject(c.Request.Context(), actor.ID, userID, tripID)
		}
		if err != nil {
			mapTripError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, updated, ctrl.avatars)
	}
}
