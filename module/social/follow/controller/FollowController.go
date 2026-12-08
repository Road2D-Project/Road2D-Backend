package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/social/follow/model/response"
	"Road-To-Destination-BE/module/social/follow/service"
	"Road-To-Destination-BE/module/social/internal/httpx"

	"github.com/gin-gonic/gin"
)

type FollowController struct {
	service *service.FollowService
	auth    *middleware.AuthenticationMiddleware
	limiter httpx.WriteLimiter
}

var _ share.RouterRegistrar = (*FollowController)(nil)
var (
	_ = response.FollowResponse{}
	_ = response.FollowListResponse{}
	_ = share.ErrorResponse{}
)

func NewFollowController(s *service.FollowService, auth *middleware.AuthenticationMiddleware, limiter httpx.WriteLimiter) *FollowController {
	return &FollowController{service: s, auth: auth, limiter: limiter}
}
func (ctrl *FollowController) RegisterRoutes(router *gin.RouterGroup) {
	users := router.Group("/users/:userId", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	users.PUT("/follow", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleFollow())...)
	users.DELETE("/follow", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleUnfollow())...)
	users.GET("/followers", ctrl.HandleListFollowers())
	users.GET("/following", ctrl.HandleListFollowing())
}
