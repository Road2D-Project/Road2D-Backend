package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model/request"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleCreatePost publishes text, media and optional trip attachments.
// @Summary Publish an ordinary, recruitment or trip post
// @Description Stored type is normal (default), recruitment or trip. Recruitment requires tripId and recruitmentType=driver|passenger|group on a public planning trip with room. Trip posts require tripId and optionally select tripDisplayFields. The author must be an active trip member for either attached type. Up to six owned READY image/video assetIds. Identical clientOperationId retries return 200; changed payload returns 409.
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
		userview.WriteJSON(c, status, out, ctrl.avatars)
	}
}
