package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/post/model/request"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleUpdatePost Edit an owned post with an expected revision.
// @Summary Edit an owned post with an expected revision
// @Description Omitted fields are preserved. Post type and attached trip identity are immutable. Null clears locationId only. archived=true archives without deleting content/ratings; false removes the manual archive flag (Trip eligibility still applies). tripDisplayFields replaces the Trip card whitelist, including [] to hide all optional fields. recruitmentType can be edited on recruitment posts. Null is rejected for body/audience/assets/archive/display fields. assetIds replaces the ordered attachments; removed assets are retired.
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
		userview.WriteJSON(c, http.StatusOK, out, ctrl.avatars)
	}
}
