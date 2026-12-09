package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleRemoveReaction Remove an own reaction including after access loss.
// @Summary Remove an own reaction including after access loss
// @Tags social-reaction
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Success 204 "Removed or already absent"
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId}/reaction [delete]
func (ctrl *ReactionController) HandleRemoveReaction() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		if err := ctrl.service.Remove(c.Request.Context(), actor, postID); err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
