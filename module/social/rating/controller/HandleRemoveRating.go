package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// @Summary Remove your own rating
// @Description Idempotently removes only the caller's rating, including when the post is no longer visible.
// @Tags social-rating
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Success 204
// @Failure 400,401,403,404,409,429 {object} share.ErrorResponse
// @Router /posts/{postId}/rating [delete]
func (ctrl *RatingController) HandleRemoveRating() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		id, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		err := ctrl.service.Remove(c.Request.Context(), actor, id)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
