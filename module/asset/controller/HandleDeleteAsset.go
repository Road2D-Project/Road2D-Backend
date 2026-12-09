package controller

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleDeleteAsset removes an owned unreferenced asset with retryable deletion state.
// @Summary Delete an owned unreferenced asset by ID
// @Tags asset
// @Security BearerAuth
// @Param assetsId path string true "Asset UUID" format(uuid)
// @Success 204 "Deleted or already deleted"
// @Failure 400,401,404,409,503 {object} share.ErrorResponse
// @Router /assets/{assetsId} [delete]
func (m *MediaAssetController) HandleDeleteAsset() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, id, ok := parseOwnedAssetRequest(c)
		if !ok {
			return
		}
		if err := m.getMediaService().DeleteAsset(c.Request.Context(), actor, id); err != nil {
			mapAssetError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
