package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/rating/service"
	"github.com/gin-gonic/gin"
)

type RatingController struct {
	service *service.RatingService
	auth    *middleware.AuthenticationMiddleware
	limiter httpx.WriteLimiter
}

func NewRatingController(s *service.RatingService, auth *middleware.AuthenticationMiddleware, limiter httpx.WriteLimiter) *RatingController {
	return &RatingController{service: s, auth: auth, limiter: limiter}
}
func (ctrl *RatingController) RegisterRoutes(router *gin.RouterGroup) {
	posts := router.Group("/posts", httpx.DisableResponseCaching(), ctrl.auth.RequireAuth())
	posts.PUT("/:postId/rating", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleSetRating())...)
	posts.DELETE("/:postId/rating", httpx.ApplyWriteRateLimit(ctrl.limiter, ctrl.HandleRemoveRating())...)
}
