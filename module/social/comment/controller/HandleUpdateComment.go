package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/comment/model/request"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleUpdateComment Edit an owned comment with an expected revision.
// @Summary Edit an owned comment with an expected revision
// @Description Supply body, assetIds, or both. Omitted fields are preserved; null is rejected. assetIds replaces the ordered list; [] removes all attachments. Text must stay nonempty. Only the comment author may edit.
// @Tags social-comment
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Param commentId path string true "Comment UUID" format(uuid)
// @Accept json
// @Param body body request.UpdateCommentRequest true "Expected revision and changed body/assetIds"
// @Success 200 {object} response.CommentResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId}/comments/{commentId} [patch]
func (ctrl *CommentController) HandleUpdateComment() gin.HandlerFunc {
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
		var in request.UpdateCommentRequest
		if !httpx.DecodeJSONBody(c, &in) {
			return
		}
		out, err := ctrl.service.Update(c.Request.Context(), actor, postID, commentID, in)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
