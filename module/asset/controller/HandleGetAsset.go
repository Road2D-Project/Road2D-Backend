package controller

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// HandleGetAsset returns metadata and a temporary viewing URL for an owned confirmed asset.
// @Summary Get an owned asset by ID
// @Tags asset
// @Produce json
// @Security BearerAuth
// @Param assetsId path string true "Asset UUID" format(uuid)
// @Success 200 {object} response.AssetResponse
// @Failure 400,401,404,409,503 {object} share.ErrorResponse
// @Router /assets/{assetsId} [get]
func (m *MediaAssetController) HandleGetAsset() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, id, ok := parseOwnedAssetRequest(c)
		if !ok {
			return
		}
		asset, err := m.getMediaService().GetAsset(c.Request.Context(), actor, id)
		if err != nil {
			mapAssetError(c, err)
			return
		}
		c.JSON(http.StatusOK, asset)
	}
}
