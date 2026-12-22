package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/social/feed/service"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model/response"

	"github.com/gin-gonic/gin"
)

type FeedController struct {
	avatars *userview.AvatarResolver
	service *service.FeedService
	auth    *middleware.AuthenticationMiddleware
}

var _ share.RouterRegistrar = (*FeedController)(nil)
var (
	_ = response.PostListResponse{}
	_ = share.ErrorResponse{}
)

func NewFeedController(s *service.FeedService, auth *middleware.AuthenticationMiddleware) *FeedController {
	return &FeedController{service: s, auth: auth}
}
func (ctrl *FeedController) RegisterRoutes(router *gin.RouterGroup) {
	feed := router.Group("/feed", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	feed.GET("", ctrl.HandleListFeed())
}
