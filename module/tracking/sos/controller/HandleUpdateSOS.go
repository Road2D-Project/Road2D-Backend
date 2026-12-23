package controller

import (
	"net/http"

	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"github.com/gin-gonic/gin"
)

// HandleUpdateSOS closes or explicitly extends an SOS owned by the actor.
// @Summary Resolve or extend SOS
// @Description Requires ownership and active membership. Extend adds durationSeconds to the existing endAt (default by type when omitted/null) and cannot exceed the maximum remaining lifetime. expectedVersion prevents duplicate extensions. Resolve retains history and is idempotent once resolved.
// @Tags tracking-sos
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param tripId path string true "Trip UUID" format(uuid)
// @Param sosId path string true "SOS UUID" format(uuid)
// @Param body body request.UpdateSOSRequest true "Action and expectedVersion"
// @Success 200 {object} response.SOSResponse
// @Failure 400,401,403,404,409,503 {object} share.ErrorResponse
// @Router /trips/{tripId}/sos/{sosId} [patch]
func (ctrl *SOSController) HandleUpdateSOS() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		trip, ok := parseID(c, "tripId")
		if !ok {
			return
		}
		id, ok := parseID(c, "sosId")
		if !ok {
			return
		}
		var req request.UpdateSOSRequest
		if !decodeBody(c, &req) {
			return
		}
		row, err := ctrl.signals.Update(c.Request.Context(), actor, trip, id, req)
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, row)
	}
}
