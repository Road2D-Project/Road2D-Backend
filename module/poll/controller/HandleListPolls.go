package controller

import (
	"Road-To-Destination-BE/module/poll/model/request"
	"Road-To-Destination-BE/module/poll/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"strconv"
)

// HandleListPolls lists polls with a stable creation-time/UUID boundary.
// @Summary List a conversation's polls
// @Tags poll
// @Security BearerAuth
// @Produce json
// @Param conversationId path string true "Conversation UUID" format(uuid)
// @Param status query string false "Lifecycle status" Enums(open,closed,cancelled)
// @Param beforeId query string false "nextBeforeId from the preceding page" format(uuid)
// @Param limit query int false "Page size, default 20, maximum 50"
// @Success 200 {object} response.PollListResponse
// @Failure 400,401,404,503 {object} share.ErrorResponse
// @Router /conversations/{conversationId}/polls [get]
func (ctrl *PollController) HandleListPolls() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := requireActor(c)
		if !ok {
			return
		}
		conversation, ok := parsePathUUID(c, "conversationId")
		if !ok {
			return
		}
		query := c.Request.URL.Query()
		for _, key := range []string{"status", "beforeId", "limit"} {
			if len(query[key]) > 1 {
				respondWithError(c, service.ErrInvalidInput)
				return
			}
		}
		in := request.ListPollsRequest{Status: c.Query("status"), Limit: 20}
		if values, present := query["limit"]; present {
			value, err := strconv.Atoi(values[0])
			if err != nil || value < 1 {
				respondWithError(c, service.ErrInvalidInput)
				return
			}
			in.Limit = value
		}
		if values, present := query["beforeId"]; present {
			id, err := uuid.Parse(values[0])
			if err != nil || id == uuid.Nil {
				respondWithError(c, service.ErrInvalidInput)
				return
			}
			in.BeforeID = &id
		}
		out, err := ctrl.polls.ListPolls(c.Request.Context(), actor, conversation, in)
		if err != nil {
			respondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
