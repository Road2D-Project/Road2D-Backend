package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model/request"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleUpdatePost Edit an owned post with an expected revision.
// @Summary Edit an owned post with an expected revision
// @Description Omitted fields are preserved. Null clears tripId/locationId only. Text, audience and assetIds cannot be null. assetIds replaces the ordered attachment list; removed assets are queued for deletion. Keep text, a trip attachment or at least one media asset.
// @Tags social-post
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Accept json
// @Param body body request.UpdatePostRequest true "Expected revision and changed fields"
// @Success 200 {object} response.PostResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId} [patch]
func (ctrl *PostController) HandleUpdatePost() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		var in request.UpdatePostRequest
		if !httpx.DecodeJSONBody(c, &in) {
			return
		}
		out, err := ctrl.service.Update(c.Request.Context(), actor, postID, in)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
