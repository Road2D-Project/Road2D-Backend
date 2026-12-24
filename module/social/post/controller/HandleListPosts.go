package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/utils/enum"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleListPosts List currently visible posts.
// @Summary List currently visible posts
// @Tags social-post
// @Produce json
// @Security BearerAuth
// @Param q query string false "Phrase in readable attached-trip name or visible main-route endpoints; case/accent/whitespace insensitive, max 256 normalized characters; not post body or author"
// @Param cursor query string false "Opaque, viewer- and query-scoped cursor"
// @Param limit query int false "Page size (1-50)" default(20)
// @Param authorId query string false "Author UUID" format(uuid)
// @Param tripId query string false "Trip UUID; requires Trip read permission" format(uuid)
// @Param locationId query string false "Catalog location UUID" format(uuid)
// @Param archived query bool false "Author-only archive management; includes manual and automatically unavailable recruitment posts"
// @Param recruitmentType query string false "Recruitment category" Enums(driver,passenger,group)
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
		location, ok := httpx.ParseOptionalQueryUUID(c, "locationId")
		if !ok {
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
		archived := false
		if values, exists := c.Request.URL.Query()["archived"]; exists {
			if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
				httpx.RespondWithError(c, common.ErrInvalidInput)
				return
			}
			archived = values[0] == "true"
		}
		var recruitmentType *enum.PostRecruitmentType
		if values, exists := c.Request.URL.Query()["recruitmentType"]; exists {
			if len(values) != 1 {
				httpx.RespondWithError(c, common.ErrInvalidInput)
				return
			}
			value, err := enum.PostRecruitmentTypeString(values[0])
			if err != nil {
				httpx.RespondWithError(c, common.ErrInvalidInput)
				return
			}
			recruitmentType = &value
		}
		available, ok := httpx.ParseAvailableQuery(c)
		if !ok {
			return
		}
		options, ok := httpx.ParsePostListOptions(c)
		if !ok {
			return
		}
		out, err := ctrl.service.List(c.Request.Context(), actor, model.ListFilter{Search: keyword, Archived: archived, RecruitmentType: recruitmentType, AuthorID: author, TripID: trip, LocationID: location, Type: postType, Available: available, Options: options}, page)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
