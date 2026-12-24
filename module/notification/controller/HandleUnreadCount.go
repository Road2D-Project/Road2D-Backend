package controller

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleUnreadCount returns the current user's unread badge count.
// @Summary Count my unread notifications
// @Tags notifications
// @Produce json
// @Security BearerAuth
// @Success 200 {object} response.UnreadCountResponse
// @Failure 401,503 {object} share.ErrorResponse
// @Router /notifications/unread-count [get]
func (ctrl *NotificationController) HandleUnreadCount() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := currentUser(c)
		if !ok {
			return
		}
		counts, err := ctrl.service.UnreadCounts(c.Request.Context(), user)
		if err != nil {
			mapNotificationError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"unreadCount": counts.Community + counts.Explore + counts.Invitations, "unreadCounts": counts})
	}
}
