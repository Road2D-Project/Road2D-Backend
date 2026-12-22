package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleListBookmarks List own saved posts that remain visible.
// @Summary List own saved posts that remain visible
// @Tags social-bookmark
// @Produce json
// @Security BearerAuth
// @Param cursor query string false "Opaque, viewer- and query-scoped cursor"
// @Param limit query int false "Page size (1-50)" default(20)
// @Param type query string false "Stored post type; omitted: all published types" Enums(normal,recruitment,trip)
// @Success 200 {object} response.BookmarkListResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /me/bookmarks [get]
func (ctrl *BookmarkController) HandleListBookmarks() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		page, ok := httpx.ParsePaginationQuery(c)
		if !ok {
			return
		}
		postType, ok := httpx.ParsePostTypeQuery(c)
		if !ok {
			return
		}
		out, err := ctrl.service.List(c.Request.Context(), actor, postType, page)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
