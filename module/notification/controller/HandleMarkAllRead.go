package controller

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleMarkAllRead marks currently visible unread inbox rows as read.
// @Summary Mark all my notifications as read
// @Tags notifications
// @Produce json
// @Security BearerAuth
// @Success 200 {object} model.ReadUpdate
// @Failure 401,429,503 {object} share.ErrorResponse
// @Router /notifications/read-all [post]
func (ctrl *NotificationController) HandleMarkAllRead() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := currentUser(c)
		if !ok {
			return
		}
		out, err := ctrl.service.MarkAllRead(c.Request.Context(), user)
		if err != nil {
			mapNotificationError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
