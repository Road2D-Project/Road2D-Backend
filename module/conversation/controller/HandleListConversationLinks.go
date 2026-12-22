package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"net/http"
	"strconv"

	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/service"
	"github.com/gin-gonic/gin"
)

// HandleListConversationLinks lists live messages containing shared web links.
// @Summary List shared conversation links
// @Description One item per live text message or media caption, with extracted HTTP(S)/www URLs and sender information. Newest messages first. Only active Trip members can read. No media signing or link previews are required.
// @Tags chat
// @Produce json
// @Security BearerAuth
// @Param conversationId path string true "Conversation UUID"
// @Param cursor query string false "Next cursor from previous page; scoped to viewer and conversation"
// @Param limit query int false "Page size (1-100)" default(30)
// @Success 200 {object} response.ConversationLinksListResponse
// @Failure 400,401,404,503 {object} share.ErrorResponse
// @Router /conversations/{conversationId}/links [get]
func (ctrl *ChatController) HandleListConversationLinks() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := currentActor(c)
		if !ok {
			return
		}
		id, ok := conversationID(c)
		if !ok {
			return
		}
		values := c.Request.URL.Query()
		query := request.ListConversationLinksRequest{Cursor: c.Query("cursor")}
		if len(values["limit"]) > 1 || len(values["cursor"]) > 1 {
			mapChatError(c, service.ErrInvalidQuery)
			return
		}
		if raw, present := values["limit"]; present {
			limit, err := strconv.Atoi(raw[0])
			if err != nil || limit < 1 {
				mapChatError(c, service.ErrInvalidQuery)
				return
			}
			query.Limit = limit
		}
		out, err := ctrl.links.ListLinks(c.Request.Context(), actor, id, query)
		if err != nil {
			mapChatError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
