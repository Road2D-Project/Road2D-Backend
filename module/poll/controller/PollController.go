package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/poll/service"
	"github.com/gin-gonic/gin"
)

type WriteLimiter interface{ RequireLimiter() gin.HandlerFunc }
type PollController struct {
	polls   *service.PollService
	auth    *middleware.AuthenticationMiddleware
	limiter WriteLimiter
}

func NewPollController(polls *service.PollService, auth *middleware.AuthenticationMiddleware, limiter WriteLimiter) *PollController {
	return &PollController{polls, auth, limiter}
}
func (ctrl *PollController) RegisterRoutes(router *gin.RouterGroup) {
	conversations := router.Group("/conversations", ctrl.auth.RequireAuth())
	conversations.GET("/:conversationId/polls", ctrl.HandleListPolls())
	create := conversations.Group("")
	if ctrl.limiter != nil {
		create.Use(ctrl.limiter.RequireLimiter())
	}
	create.POST("/:conversationId/polls", ctrl.HandleCreatePoll())
	polls := router.Group("/polls", ctrl.auth.RequireAuth())
	polls.GET("/:pollId", ctrl.HandleGetPoll())
	write := polls.Group("")
	if ctrl.limiter != nil {
		write.Use(ctrl.limiter.RequireLimiter())
	}
	write.PUT("/:pollId/vote", ctrl.HandleCastVote())
	write.DELETE("/:pollId/vote", ctrl.HandleWithdrawVote())
	write.POST("/:pollId/close", ctrl.HandleClosePoll())
	write.POST("/:pollId/cancel", ctrl.HandleCancelPoll())
}
