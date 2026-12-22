package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/comment/model/request"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleCreateComment Create a comment or reply to a live root.
// @Summary Create a comment or reply to a live root
// @Description Nonempty text is required. Optional assetIds claims up to six owned confirmed image/video assets in display order. Creation and attachment changes are atomic.
// @Tags social-comment
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Accept json
// @Param body body request.CreateCommentRequest true "Comment and optional parent root UUID"
// @Success 201,200 {object} response.CommentResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId}/comments [post]
func (ctrl *CommentController) HandleCreateComment() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		var in request.CreateCommentRequest
		if !httpx.DecodeJSONBody(c, &in) {
			return
		}
		out, err := ctrl.service.Create(c.Request.Context(), actor, postID, in)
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
