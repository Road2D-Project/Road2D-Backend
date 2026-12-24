package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/feed/model"
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/utils/enum"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleListFeed Read the chronological home or explore feed.
// @Summary Read the chronological home or explore feed
// @Tags social-feed
// @Produce json
// @Security BearerAuth
// @Param q query string false "Phrase in readable attached-trip name or visible main-route endpoints; case/accent/whitespace insensitive, max 256 normalized characters; not post body or author"
// @Param cursor query string false "Opaque, viewer- and query-scoped cursor"
// @Param limit query int false "Page size (1-50)" default(20)
// @Param mode query string false "home or explore" default(home)
// @Param type query string false "Stored post type; omitted: all published types" Enums(normal,recruitment,trip)
// @Param available query bool false "Only posts with a readable trip attachment"
// @Param sortBy query string false "Sort field" Enums(createdAt,rating,distance) default(createdAt)
// @Param sortOrder query string false "Sort order" Enums(asc,desc) default(desc)
// @Param minDistanceM query number false "Minimum visible main-route distance in meters"
// @Param maxDistanceM query number false "Maximum visible main-route distance in meters"
// @Param minDays query int false "Minimum trip duration in 24-hour periods, rounded up"
// @Param maxDays query int false "Maximum trip duration in 24-hour periods, rounded up"
// @Success 200 {object} response.PostListResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /feed [get]
func (ctrl *FeedController) HandleListFeed() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		page, ok := httpx.ParsePaginationQuery(c)
		if !ok {
			return
		}
		raw := c.DefaultQuery("mode", "home")
		if len(c.Request.URL.Query()["mode"]) > 1 {
			httpx.RespondWithError(c, common.ErrInvalidInput)
			return
		}
		mode, err := enum.FeedModeString(raw)
		if err != nil {
			httpx.RespondWithError(c, common.ErrInvalidInput)
			return
		}
		postType, ok := httpx.ParsePostTypeQuery(c)
		if !ok {
			return
		}
		keyword, ok := httpx.ParseSearchQuery(c)
		if !ok {
			return
		}
		available, ok := httpx.ParseAvailableQuery(c)
		if !ok {
			return
		}
		options, ok := httpx.ParsePostListOptions(c)
		if !ok {
			return
		}
		out, err := ctrl.service.List(c.Request.Context(), model.FeedQuery{Search: keyword, ViewerID: actor, Mode: mode, Type: postType, Cursor: page.Cursor, Limit: page.Limit, Available: available, Options: options})
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
