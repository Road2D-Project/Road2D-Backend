package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/social/bookmark/model/response"
	"Road-To-Destination-BE/module/social/bookmark/service"
	"Road-To-Destination-BE/module/social/internal/httpx"

	"github.com/gin-gonic/gin"
)

type BookmarkController struct {
	avatars *userview.AvatarResolver
	service *service.BookmarkService
	auth    *middleware.AuthenticationMiddleware
	limiter httpx.WriteLimiter
}

var _ share.RouterRegistrar = (*BookmarkController)(nil)
var (
	_ = response.BookmarkResponse{}
	_ = response.BookmarkListResponse{}
	_ = share.ErrorResponse{}
)

func NewBookmarkController(s *service.BookmarkService, auth *middleware.AuthenticationMiddleware, limiter httpx.WriteLimiter) *BookmarkController {
	return &BookmarkController{service: s, auth: auth, limiter: limiter}
}
func (ctrl *BookmarkController) RegisterRoutes(router *gin.RouterGroup) {
	saved := router.Group("/posts/:postId/bookmark", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	saved.PUT("", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleSetBookmark())...)
	saved.DELETE("", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleRemoveBookmark())...)
	me := router.Group("/me/bookmarks", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	me.GET("", ctrl.HandleListBookmarks())
}
