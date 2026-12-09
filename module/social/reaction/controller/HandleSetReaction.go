package controller

import (
	"Road-To-Destination-BE/module/social/internal/httpx"
	"Road-To-Destination-BE/module/social/reaction/model/request"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleSetReaction Like a visible post idempotently.
// @Summary Like a visible post idempotently
// @Tags social-reaction
// @Produce json
// @Security BearerAuth
// @Param postId path string true "Post UUID" format(uuid)
// @Accept json
// @Param body body request.SetReactionRequest true "Reaction kind: like"
// @Success 200 {object} response.ReactionResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /posts/{postId}/reaction [put]
func (ctrl *ReactionController) HandleSetReaction() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := httpx.RequireCurrentUserID(c)
		if !ok {
			return
		}
		postID, ok := httpx.ParsePathUUID(c, "postId")
		if !ok {
			return
		}
		var in request.SetReactionRequest
		if !httpx.DecodeJSONBody(c, &in) {
			return
		}
		out, err := ctrl.service.Set(c.Request.Context(), actor, postID, in)
		if err != nil {
			httpx.RespondWithError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}
