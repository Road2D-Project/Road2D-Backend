package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleDeleteComment Tombstone a comment as its author or post owner.
// @Summary Tombstone a comment as its author or post owner
// @Tags social-comment
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Param commentId path string true "Comment UUID" format(uuid)
// @Success 204 "Deleted or already tombstoned"
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId}/comments/{commentId} [delete]
func (ctrl *CommentController) HandleDeleteComment() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		commentID, ok := httpx.ParsePathUUID(c, "commentId")
		if !ok {
			return
		}
		if err := ctrl.service.Delete(c.Request.Context(), actor, postID, commentID); err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
