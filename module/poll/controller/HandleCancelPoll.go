package controller

import (
	"Road-To-Destination-BE/module/poll/model/request"
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleCancelPoll cancels an open poll without selecting a winner.
// @Summary Cancel a poll as its creator or a trip leader/admin
// @Tags poll
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param pollId path string true "Poll UUID" format(uuid)
// @Param body body request.CancelPollRequest false "Optional reason, maximum 500 characters"
// @Success 200 {object} response.PollResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /polls/{pollId}/cancel [post]
func (ctrl *PollController) HandleCancelPoll() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		id, ok := parsePathUUID(c, "pollId")
		if !ok {
			return
		}
		var in request.CancelPollRequest
		if !decodeJSONBody(c, &in, true) {
			return
		}
		out, err := ctrl.polls.CancelPoll(c.Request.Context(), actor, id, in.Reason)
		if err != nil {
			respondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
