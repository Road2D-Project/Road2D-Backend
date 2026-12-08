package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/reaction/model/response"
	"Road-To-Destination-BE/module/social/reaction/service"

	"github.com/gin-gonic/gin"
)

type ReactionController struct {
	service *service.ReactionService
	auth    *middleware.AuthenticationMiddleware
	limiter httpx.WriteLimiter
}

var _ share.RouterRegistrar = (*ReactionController)(nil)
var (
	_ = response.ReactionResponse{}
	_ = share.ErrorResponse{}
)

func NewReactionController(s *service.ReactionService, auth *middleware.AuthenticationMiddleware, limiter httpx.WriteLimiter) *ReactionController {
	return &ReactionController{service: s, auth: auth, limiter: limiter}
}
func (ctrl *ReactionController) RegisterRoutes(router *gin.RouterGroup) {
	reactions := router.Group("/posts/:postId/reaction", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	reactions.PUT("", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleSetReaction())...)
	reactions.DELETE("", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleRemoveReaction())...)
}
