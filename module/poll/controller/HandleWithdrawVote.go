package controller

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleWithdrawVote removes the caller's ballot while the poll is open.
// @Summary Withdraw the caller's vote before the deadline
// @Tags poll
// @Security BearerAuth
// @Produce json
// @Param pollId path string true "Poll UUID" format(uuid)
// @Success 200 {object} response.PollResponse
// @Failure 400,401,404,409,413,429,503 {object} share.ErrorResponse
// @Router /polls/{pollId}/vote [delete]
func (ctrl *PollController) HandleWithdrawVote() gin.HandlerFunc {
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
		out, err := ctrl.polls.WithdrawVote(c.Request.Context(), actor, id)
		if err != nil {
			respondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
