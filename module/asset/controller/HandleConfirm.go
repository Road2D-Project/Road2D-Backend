package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/asset/repository"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/share"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HandleConfirm verifies uploader ownership and uploaded metadata before changing state.
// @Summary Confirm an owned asset upload
// @Tags asset
// @Produce json
// @Security BearerAuth
// @Param assetsId path string true "Asset UUID" format(uuid)
// @Success 200 {string} string "Confirmed asset UUID"
// @Failure 400,401,404,409,413,503 {object} share.ErrorResponse
// @Router /assets/{assetsId}/confirm [post]
func (m *MediaAssetController) HandleConfirm() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := middleware.GetCurrentUser(c)
		if user == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Unauthorized"))
			return
		}
		c.Header("Cache-Control", "private, no-store")
		raw := c.Param("assetsId")
		assetId, err := uuid.Parse(raw)
		if err != nil || assetId == uuid.Nil {
			c.JSON(http.StatusBadRequest, share.NewError(http.StatusBadRequest, "invalid asset ID"))
			return
		}
		confirm, err := m.getMediaService().Confirm(c.Request.Context(), user.ID, assetId)
		if err != nil {
			mapAssetError(c, err)
			return
		}
		c.JSON(http.StatusOK, confirm)
	}
}
func (m *MediaAssetController) getMediaService() *service.AssetMediaService {
	repo := repository.NewAssetRepository(m.db)
	svc := service.NewAssetMediaService(repo, m.storageClient).WithAttachmentReads(m.attachmentReads).WithMessageUploads(m.messageUploads)
	return svc
}
