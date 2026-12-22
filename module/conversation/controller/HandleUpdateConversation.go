package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"net/http"

	"Road-To-Destination-BE/module/conversation/model/request"
	"github.com/gin-gonic/gin"
)

// HandleUpdateConversation changes shared chat information for active members.
// @Summary Update conversation name or avatar
// @Tags chat
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param conversationId path string true "Conversation UUID"
// @Param body body request.UpdateConversationRequest true "Name (1-255 characters), avt_url (HTTP(S) URL, null or empty to clear)"
// @Success 200 {object} response.ConversationResponse
// @Failure 400,401,404,413,503 {object} share.ErrorResponse
// @Router /conversations/{conversationId} [patch]
func (ctrl *ChatController) HandleUpdateConversation() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := currentActor(c)
		if !ok {
			return
		}
		id, ok := conversationID(c)
		if !ok {
			return
		}
		var req request.UpdateConversationRequest
		if !bindChatJSON(c, &req) {
			return
		}
		out, err := ctrl.state.UpdateConversation(c.Request.Context(), actor, id, req)
		if err != nil {
			mapChatError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
