package controller

import (
	"Road-To-Destination-BE/module/notification/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
)

// HandleMarkRead marks one owned notification as read idempotently.
// @Summary Mark a notification as read
// @Tags notifications
// @Produce json
// @Security BearerAuth
// @Param notificationId path string true "Notification UUID" format(uuid)
// @Success 200 {object} model.ReadUpdate
// @Failure 400,401,404,429,503 {object} share.ErrorResponse
// @Router /notifications/{notificationId}/read [patch]
func (ctrl *NotificationController) HandleMarkRead() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := currentUser(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("notificationId"))
		if err != nil {
			mapNotificationError(c, service.ErrInvalidInput)
			return
		}
		out, err := ctrl.service.MarkRead(c.Request.Context(), user, id)
		if err != nil {
			mapNotificationError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
