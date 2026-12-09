package controller

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleGetPoll returns current counts, the caller's choice, and a frozen result.
// @Summary Read a poll as a current active trip member
// @Tags poll
// @Security BearerAuth
// @Produce json
// @Param pollId path string true "Poll UUID" format(uuid)
// @Success 200 {object} response.PollResponse
// @Failure 400,401,404,503 {object} share.ErrorResponse
// @Router /polls/{pollId} [get]
func (ctrl *PollController) HandleGetPoll() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		id, ok := parsePathUUID(c, "pollId")
		if !ok {
			return
		}
		out, err := ctrl.polls.GetPoll(c.Request.Context(), actor, id)
		if err != nil {
			respondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
