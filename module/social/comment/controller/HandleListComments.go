package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleListComments List root comments and retained root placeholders.
// @Summary List root comments and retained root placeholders
// @Tags social-comment
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Param cursor query string false "Opaque, viewer- and query-scoped cursor"
// @Param limit query int false "Page size (1-50)" default(20)
// @Success 200 {object} response.CommentListResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId}/comments [get]
func (ctrl *CommentController) HandleListComments() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		page, ok := httpx.ParsePaginationQuery(c)
		if !ok {
			return
		}
		out, err := ctrl.service.List(c.Request.Context(), actor, postID, nil, page)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
