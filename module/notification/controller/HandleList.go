package controller

import (
	"Road-To-Destination-BE/module/notification/model/request"
	"Road-To-Destination-BE/module/notification/service"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
)

// HandleList lists the authenticated user's durable notifications.
// @Summary List my notifications
// @Tags notifications
// @Produce json
// @Security BearerAuth
// @Param limit query int false "Page size (1-100), default 20"
// @Param cursor query string false "Cursor from the preceding page"
// @Param unreadOnly query bool false "Only unread notifications"
// @Param category query string false "Notification category" Enums(community,explore,invitations)
// @Param type query string false "Exact notification type"
// @Success 200 {object} response.ListResponse
// @Failure 400,401,503 {object} share.ErrorResponse
// @Router /notifications [get]
func (ctrl *NotificationController) HandleList() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := currentUser(c)
		if !ok {
			return
		}
		input := request.ListRequest{Limit: 20}
		query := c.Request.URL.Query()
		for name, values := range query {
			if len(values) != 1 {
				mapNotificationError(c, service.ErrInvalidInput)
				return
			}
			switch name {
			case "limit":
				value, err := strconv.Atoi(values[0])
				if err != nil {
					mapNotificationError(c, service.ErrInvalidInput)
					return
				}
				input.Limit = value
			case "cursor":
				input.Cursor = values[0]
			case "category":
				input.Category = values[0]
				if input.Category == "" {
					mapNotificationError(c, service.ErrInvalidInput)
					return
				}
			case "type":
				input.Type = values[0]
				if input.Type == "" {
					mapNotificationError(c, service.ErrInvalidInput)
					return
				}
			case "unreadOnly":
				if values[0] != "true" && values[0] != "false" {
					mapNotificationError(c, service.ErrInvalidInput)
					return
				}
				input.UnreadOnly = values[0] == "true"
			default:
				mapNotificationError(c, service.ErrInvalidInput)
				return
			}
		}
		out, err := ctrl.service.List(c.Request.Context(), user, input)
		if err != nil {
			mapNotificationError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
