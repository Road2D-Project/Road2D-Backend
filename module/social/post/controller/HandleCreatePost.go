package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model/request"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleCreatePost publishes text, media and optional trip attachments.
// @Summary Publish a text, media or trip post
// @Description Up to six owned confirmed image/video assetIds, in display order. Assets are claimed atomically and cannot be reused. Identical clientOperationId retries return 200 with replayed=true; changed payload returns 409.
// @Tags social-post
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param body body request.CreatePostRequest true "Post and client operation UUID"
// @Success 201,200 {object} response.PostResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts [post]
func (ctrl *PostController) HandleCreatePost() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		var in request.CreatePostRequest
		if !httpx.DecodeJSONBody(c, &in) {
			return
		}
		out, err := ctrl.service.Create(c.Request.Context(), actor, in)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		status := http.StatusCreated
		if out.Replayed {
			status = http.StatusOK
		}
		c.JSON(status, out)
	}
}
