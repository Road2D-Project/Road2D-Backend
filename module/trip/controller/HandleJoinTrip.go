package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/trip/model/response"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var _ = response.TripMemberResponse{}

// HandleJoinTrip looks up the trip by invite token and records a pending join
// request. A leader or admin must approve it before the caller has a seat.
//
// @Summary      Request to join a trip via invite link
// @Description  Authenticated caller opens a pending request for a public or private planning trip using its invite token. A leader/admin approves it. Closed/full trips or existing active/invited/pending memberships return 409. The token is revalidated under the trip lock.
// @Tags         trips
// @Accept json
// @Param body body share.JoinRequest false "Optional introduction, at most 500 characters"
// @Produce      json
// @Security     BearerAuth
// @Param        token  path      string  true  "Invite token (UUID)"
// @Success      200    {object}  response.TripMemberResponse
// @Failure      400    {object}  share.ErrorResponse
// @Failure      401    {object}  share.ErrorResponse
// @Failure      404    {object}  share.ErrorResponse
// @Failure      409    {object}  share.ErrorResponse
// @Failure 503 {object} share.ErrorResponse "Profile image lookup or signing unavailable"
// @Router       /trips/join/{token} [post]
func (ctrl *TripController) HandleJoinTrip() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		token := strings.TrimSpace(c.Param("token"))
		if _, err := uuid.Parse(token); err != nil {
			jsonError(c, http.StatusBadRequest, "invalid invite token")
			return
		}
		message, valid := share.DecodeJoinMessage(c)
		if !valid {
			return
		}
		joined, err := ctrl.joinTripService().Join(c.Request.Context(), user, token, message)
		if err != nil {
			mapTripError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, joined, ctrl.avatars)
	}
}
