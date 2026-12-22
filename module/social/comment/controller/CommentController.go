package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/social/comment/model/response"
	"Road-To-Destination-BE/module/social/comment/service"
	"Road-To-Destination-BE/module/social/internal/httpx"

	"github.com/gin-gonic/gin"
)

type CommentController struct {
	avatars *userview.AvatarResolver
	service *service.CommentService
	auth    *middleware.AuthenticationMiddleware
	limiter httpx.WriteLimiter
}

var _ share.RouterRegistrar = (*CommentController)(nil)
var (
	_ = response.CommentResponse{}
	_ = response.CommentListResponse{}
	_ = share.ErrorResponse{}
)

func NewCommentController(s *service.CommentService, auth *middleware.AuthenticationMiddleware, limiter httpx.WriteLimiter) *CommentController {
	return &CommentController{service: s, auth: auth, limiter: limiter}
}
func (ctrl *CommentController) RegisterRoutes(router *gin.RouterGroup) {
	comments := router.Group("/posts/:postId/comments", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	comments.POST("", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleCreateComment())...)
	comments.GET("", ctrl.HandleListComments())
	comments.PATCH("/:commentId", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleUpdateComment())...)
	comments.DELETE("/:commentId", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleDeleteComment())...)
	comments.GET("/:commentId/replies", ctrl.HandleListReplies())
}
