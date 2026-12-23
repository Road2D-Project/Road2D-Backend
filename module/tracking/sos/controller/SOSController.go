package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/tracking/sos/service"

	"github.com/gin-gonic/gin"
)

type WriteLimiter interface{ RequireLimiter() gin.HandlerFunc }

type SOSController struct {
	signals *service.SOSService
	auth    *middleware.AuthenticationMiddleware
	limiter WriteLimiter
}

func NewSOSController(signals *service.SOSService, auth *middleware.AuthenticationMiddleware, limiter WriteLimiter) *SOSController {
	return &SOSController{signals: signals, auth: auth, limiter: limiter}
}

func (ctrl *SOSController) RegisterRoutes(router *gin.RouterGroup) {
	trips := router.Group("/trips", ctrl.auth.RequireAuth())
	trips.GET("/:tripId/sos", ctrl.HandleListSOS())
	write := trips.Group("")
	if ctrl.limiter != nil {
		write.Use(ctrl.limiter.RequireLimiter())
	}
	write.POST("/:tripId/sos", ctrl.HandleCreateSOS())
	write.PATCH("/:tripId/sos/:sosId", ctrl.HandleUpdateSOS())
}
