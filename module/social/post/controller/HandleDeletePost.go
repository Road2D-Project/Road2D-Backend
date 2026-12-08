package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleDeletePost Tombstone an owned post.
// @Summary Tombstone an owned post
// @Tags social-post
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Success 204 "Deleted or already tombstoned"
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId} [delete]
func (ctrl *PostController) HandleDeletePost() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		if err := ctrl.service.Delete(c.Request.Context(), actor, postID); err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
