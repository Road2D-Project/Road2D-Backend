package controller

import (
	"Road-To-Destination-BE/module/poll/model/request"
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleCastVote sets or replaces the caller's single selection.
// @Summary Cast or replace a poll vote before its deadline
// @Tags poll
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param pollId path string true "Poll UUID" format(uuid)
// @Param body body request.VoteRequest true "An option of this poll"
// @Success 200 {object} response.PollResponse
// @Failure 400,401,404,409,413,429,503 {object} share.ErrorResponse
// @Router /polls/{pollId}/vote [put]
func (ctrl *PollController) HandleCastVote() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		id, ok := parsePathUUID(c, "pollId")
		if !ok {
			return
		}
		var in request.VoteRequest
		if !decodeJSONBody(c, &in, false) {
			return
		}
		out, err := ctrl.polls.CastVote(c.Request.Context(), actor, id, in.OptionID)
		if err != nil {
			respondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
