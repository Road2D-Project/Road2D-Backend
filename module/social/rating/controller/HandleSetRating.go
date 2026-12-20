package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/rating/model/request"
	"github.com/gin-gonic/gin"
	"net/http"
)

// @Summary Set your rating on a trip post
// @Description A visible, unarchived trip post can be rated by active trip participants after the trip is completed. One rating per user/post; PUT replaces the score. Read aggregates and viewerRating on the post response.
// @Tags social-rating
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Accept json
// @Param body body request.SetRatingRequest true "Integer score from 1 to 5"
// @Success 204
// @Failure 400,401,403,404,409,429 {object} share.ErrorResponse
// @Router /posts/{postId}/rating [put]
func (ctrl *RatingController) HandleSetRating() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		id, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		var in request.SetRatingRequest
		if !httpx.DecodeJSONBody(c, &in) {
			return
		}
		err := ctrl.service.Set(c.Request.Context(), actor, id, in.Score)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
