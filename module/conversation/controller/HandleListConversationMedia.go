package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"net/http"

	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/service"
	"github.com/gin-gonic/gin"
)

// HandleListConversationMedia returns individual images/videos with their senders.
// @Summary List shared conversation images and videos
// @Tags chat
// @Produce json
// @Security BearerAuth
// @Param conversationId path string true "Conversation UUID"
// @Param type query string false "Media type; omit for both" Enums(image,video)
// @Param senderId query string false "Sender UUID"
// @Param cursor query string false "Next cursor from previous page; keep filters unchanged"
// @Param limit query int false "Page size, default 30, maximum 100"
// @Success 200 {object} response.ConversationMediaListResponse
// @Failure 400,401,404,503 {object} share.ErrorResponse
// @Router /conversations/{conversationId}/media [get]
func (ctrl *ChatController) HandleListConversationMedia() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := currentActor(c)
		if !ok {
			return
		}
		id, ok := conversationID(c)
		if !ok {
			return
		}
		var query request.ListConversationMediaRequest
		if err := c.ShouldBindQuery(&query); err != nil {
			mapChatError(c, service.ErrInvalidQuery)
			return
		}
		out, err := ctrl.media.ListMedia(c.Request.Context(), actor, id, query)
		if err != nil {
			mapChatError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
