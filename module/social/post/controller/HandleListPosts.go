package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleListPosts List currently visible posts.
// @Summary List currently visible posts
// @Tags social-post
// @Produce json
// @Security BearerAuth
// @Param cursor query string false "Opaque, viewer- and query-scoped cursor"
// @Param limit query int false "Page size (1-50)" default(20)
// @Param authorId query string false "Author UUID" format(uuid)
// @Param tripId query string false "Trip UUID; requires Trip read permission" format(uuid)
// @Success 200 {object} response.PostListResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts [get]
func (ctrl *PostController) HandleListPosts() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		page, ok := httpx.ParsePaginationQuery(c)
		if !ok {
			return
		}
		author, ok := httpx.ParseOptionalQueryUUID(c, "authorId")
		if !ok {
			return
		}
		trip, ok := httpx.ParseOptionalQueryUUID(c, "tripId")
		if !ok {
			return
		}
		out, err := ctrl.service.List(c.Request.Context(), actor, model.ListFilter{AuthorID: author, TripID: trip}, page)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
