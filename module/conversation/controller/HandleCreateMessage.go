package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/conversation/model/request"
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleCreateMessage persists text/media, attachment claims and outbox atomically.
// @Summary Send a text or media message
// @Description Supply text or up to six confirmed assetIds reserved for this conversation, optionally with a caption/reply. Combined media size is at most 100,000,000 bytes. Retry unchanged clientMessageId safely.
// @Tags chat
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param conversationId path string true "Conversation UUID"
// @Param body body request.CreateMessageRequest true "Client UUID, text and optional reply"
// @Success 201,200 {object} response.MessageResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /conversations/{conversationId}/messages [post]
func (ctrl *ChatController) HandleCreateMessage() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := currentActor(c)
		if !ok {
			return
		}
		id, ok := conversationID(c)
		if !ok {
			return
		}
		var req request.CreateMessageRequest
		if !bindChatJSON(c, &req) {
			return
		}
		out, created, err := ctrl.messages.CreateMessage(c.Request.Context(), actor, id, req)
		if err != nil {
			mapChatError(c, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		userview.WriteJSON(c, status, out, ctrl.avatars)
	}
}
