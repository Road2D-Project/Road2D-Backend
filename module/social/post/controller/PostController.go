package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model/response"
	"Road-To-Destination-BE/module/social/post/service"

	"github.com/gin-gonic/gin"
)

type PostController struct {
	avatars *userview.AvatarResolver
	service *service.PostService
	auth    *middleware.AuthenticationMiddleware
	limiter httpx.WriteLimiter
}

var _ share.RouterRegistrar = (*PostController)(nil)
var (
	_ = response.PostResponse{}
	_ = response.PostListResponse{}
	_ = share.ErrorResponse{}
)

func NewPostController(s *service.PostService, auth *middleware.AuthenticationMiddleware, limiter httpx.WriteLimiter) *PostController {
	return &PostController{service: s, auth: auth, limiter: limiter}
}
func (ctrl *PostController) RegisterRoutes(router *gin.RouterGroup) {
	posts := router.Group("/posts", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	posts.POST("", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleCreatePost())...)
	posts.GET("", ctrl.HandleListPosts())
	posts.GET("/:postId", ctrl.HandleGetPost())
	posts.PATCH("/:postId", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleUpdatePost())...)
	posts.DELETE("/:postId", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleDeletePost())...)
}
