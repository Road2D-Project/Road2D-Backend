package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleUnfollow Remove own directed follow idempotently.
// @Summary Remove own directed follow idempotently
// @Tags social-follow
// @Produce json
// @Security BearerAuth
// @Param userId path string true "User UUID" format(uuid)
// @Success 204 "Removed or already absent"
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /users/{userId}/follow [delete]
func (ctrl *FollowController) HandleUnfollow() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		target, ok := httpx.ParsePathUUID(c, "userId")
		if !ok {
			return
		}
		if err := ctrl.service.Unfollow(c.Request.Context(), actor, target); err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
