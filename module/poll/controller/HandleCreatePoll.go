package controller

import (
	"Road-To-Destination-BE/module/poll/model/request"
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleCreatePoll publishes a text poll and its chat message atomically.
// @Summary Create a text poll in a trip conversation
// @Description Active members only. Require 2-10 immutable text options, a future endsAt and clientMessageId. Same-payload retries return 200; changed retries return 409. Destination options are deferred.
// @Tags poll
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param conversationId path string true "Conversation UUID" format(uuid)
// @Param body body request.CreatePollRequest true "Question, deadline, and text options"
// @Success 201,200 {object} response.PollResponse
// @Failure 400,401,404,409,413,429,503 {object} share.ErrorResponse
// @Router /conversations/{conversationId}/polls [post]
func (ctrl *PollController) HandleCreatePoll() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		conversation, ok := parsePathUUID(c, "conversationId")
		if !ok {
			return
		}
		var in request.CreatePollRequest
		if !decodeJSONBody(c, &in, false) {
			return
		}
		out, err := ctrl.polls.CreatePoll(c.Request.Context(), actor, conversation, in)
		if err != nil {
			respondWithError(c, err)
			return
		}
		status := http.StatusCreated
		if out.Replayed {
			status = http.StatusOK
		}
		c.JSON(status, out)
	}
}
