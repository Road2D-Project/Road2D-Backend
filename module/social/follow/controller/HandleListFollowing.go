package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleListFollowing List a user's following.
// @Summary List a user's following
// @Tags social-follow
// @Produce json
// @Security BearerAuth
// @Param userId path string true "User UUID" format(uuid)
// @Param cursor query string false "Opaque, viewer- and query-scoped cursor"
// @Param q query string false "Username or display name fragment (max 100 characters); literal substring"
// @Param limit query int false "Page size (1-50)" default(20)
// @Success 200 {object} response.FollowListResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /users/{userId}/following [get]
func (ctrl *FollowController) HandleListFollowing() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		target, ok := httpx.ParsePathUUID(c, "userId")
		if !ok {
			return
		}
		page, ok := httpx.ParsePaginationQuery(c)
		if !ok {
			return
		}
		search, ok := parseFollowSearch(c)
		if !ok {
			return
		}
		out, err := ctrl.service.List(c.Request.Context(), actor, target, false, search, page)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
