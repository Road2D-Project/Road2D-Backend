package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleSetBookmark Privately save a visible post.
// @Summary Privately save a visible post
// @Tags social-bookmark
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Success 200 {object} response.BookmarkResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId}/bookmark [put]
func (ctrl *BookmarkController) HandleSetBookmark() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		if !httpx.ValidateEmptyBody(c) {
			return
		}
		out, err := ctrl.service.Set(c.Request.Context(), actor, postID)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
