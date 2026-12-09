package controller

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleClosePoll freezes eligible votes; a repeated close returns that result.
// @Summary Close a poll as its creator or a trip leader/admin
// @Tags poll
// @Security BearerAuth
// @Produce json
// @Param pollId path string true "Poll UUID" format(uuid)
// @Success 200 {object} response.PollResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /polls/{pollId}/close [post]
func (ctrl *PollController) HandleClosePoll() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		id, ok := parsePathUUID(c, "pollId")
		if !ok {
			return
		}
		var empty struct{}
		if !decodeJSONBody(c, &empty, true) {
			return
		}
		out, err := ctrl.polls.ClosePoll(c.Request.Context(), actor, id)
		if err != nil {
			respondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
