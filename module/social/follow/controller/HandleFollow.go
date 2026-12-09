package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleFollow Follow another user idempotently.
// @Summary Follow another user idempotently
// @Tags social-follow
// @Produce json
// @Security BearerAuth
// @Param userId path string true "User UUID" format(uuid)
// @Success 200 {object} response.FollowResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /users/{userId}/follow [put]
func (ctrl *FollowController) HandleFollow() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		target, ok := httpx.ParsePathUUID(c, "userId")
		if !ok {
			return
		}
		if !httpx.ValidateEmptyBody(c) {
			return
		}
		out, err := ctrl.service.Follow(c.Request.Context(), actor, target)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
