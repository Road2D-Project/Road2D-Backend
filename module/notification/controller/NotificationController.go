package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/model/response"
	"Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/notification/service"
	"Road-To-Destination-BE/module/share"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
)

type WriteLimiter interface{ RequireLimiter() gin.HandlerFunc }

var (
	_ = response.ListResponse{}
	_ = response.UnreadCountResponse{}
	_ = model.ReadUpdate{}
)

type NotificationController struct {
	service *service.NotificationService
	auth    *middleware.AuthenticationMiddleware
	limiter WriteLimiter
}

func NewNotificationController(s *service.NotificationService, auth *middleware.AuthenticationMiddleware, limiter WriteLimiter) *NotificationController {
	return &NotificationController{service: s, auth: auth, limiter: limiter}
}

func (ctrl *NotificationController) RegisterRoutes(router *gin.RouterGroup) {
	group := router.Group("/notifications", func(c *gin.Context) { c.Header("Cache-Control", "private, no-store"); c.Next() }, ctrl.auth.RequireAuth())
	group.GET("", ctrl.HandleList())
	group.GET("/unread-count", ctrl.HandleUnreadCount())
	writes := group.Group("")
	if ctrl.limiter != nil {
		writes.Use(ctrl.limiter.RequireLimiter())
	}
	writes.PATCH("/:notificationId/read", ctrl.HandleMarkRead())
	writes.POST("/read-all", ctrl.HandleMarkAllRead())
}

func currentUser(c *gin.Context) (uuid.UUID, bool) {
	user := middleware.GetCurrentUser(c)
	if user == nil || user.ID == uuid.Nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Unauthorized"))
		return uuid.Nil, false
	}
	return user.ID, true
}

func mapNotificationError(c *gin.Context, err error) {
	status, message := http.StatusServiceUnavailable, "Notifications temporarily unavailable"
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		status, message = http.StatusBadRequest, "Invalid notification input"
	case errors.Is(err, repository.ErrNotFound):
		status, message = http.StatusNotFound, "Notification not found"
	}
	c.JSON(status, share.NewError(status, message))
}
