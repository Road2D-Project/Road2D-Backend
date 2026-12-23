package controller

import (
	"net/http"

	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"Road-To-Destination-BE/module/tracking/sos/service"
	"github.com/gin-gonic/gin"
)

// HandleListSOS returns current signals or retained history to active members.
// @Summary List trip SOS history
// @Tags tracking-sos
// @Produce json
// @Security BearerAuth
// @Param tripId path string true "Trip UUID" format(uuid)
// @Param status query string false "Status filter" Enums(active,expired,resolved,replaced)
// @Param limit query int false "Page size (1-100, default 50)"
// @Param offset query int false "Page offset (0-10000)"
// @Success 200 {object} response.SOSListResponse
// @Failure 400,401,403,404,503 {object} share.ErrorResponse
// @Router /trips/{tripId}/sos [get]
func (ctrl *SOSController) HandleListSOS() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		trip, ok := parseID(c, "tripId")
		if !ok {
			return
		}
		var query request.ListSOSRequest
		for key, values := range c.Request.URL.Query() {
			if (key != "status" && key != "limit" && key != "offset") || len(values) != 1 {
				respondError(c, service.ErrInvalidInput)
				return
			}
		}
		if err := c.ShouldBindQuery(&query); err != nil {
			respondError(c, service.ErrInvalidInput)
			return
		}
		listed, err := ctrl.signals.List(c.Request.Context(), actor, trip, query)
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, listed)
	}
}
