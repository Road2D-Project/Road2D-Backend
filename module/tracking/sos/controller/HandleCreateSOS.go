package controller

import (
	"net/http"

	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"github.com/gin-gonic/gin"
)

// HandleCreateSOS records a quick signal and an outbox event atomically.
// @Summary Create SOS
// @Description Active members of active/stay trips can create their own SOS. Omitted/null durationSeconds uses the type's default. A new operation replaces the user's previous open SOS. Reusing clientMessageId with the same normalized request returns the existing record without extending its lifetime.
// @Tags tracking-sos
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param tripId path string true "Trip UUID" format(uuid)
// @Param body body request.CreateSOSRequest true "SOS operation"
// @Success 201 {object} response.SOSResponse
// @Success 200 {object} response.SOSResponse "Idempotent replay"
// @Failure 400,401,403,404,409,503 {object} share.ErrorResponse
// @Router /trips/{tripId}/sos [post]
func (ctrl *SOSController) HandleCreateSOS() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		trip, ok := parseID(c, "tripId")
		if !ok {
			return
		}
		var req request.CreateSOSRequest
		if !decodeBody(c, &req) {
			return
		}
		row, created, err := ctrl.signals.Create(c.Request.Context(), actor, trip, req)
		if err != nil {
			respondError(c, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		c.JSON(status, row)
	}
}
