package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/asset/repository"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/utils/enum"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HandleConfirm queues byte inspection; only READY assets can be attached or viewed.
// @Summary Confirm an owned asset upload
// @Description Returns PROCESSING while inspection runs. Poll GET /assets/{assetsId} until READY or REJECTED.
// @Tags asset
// @Produce json
// @Security BearerAuth
// @Param assetsId path string true "Asset UUID" format(uuid)
// @Success 200 {object} response.AssetResponse "Already READY"
// @Success 202 {object} response.AssetResponse "Queued for inspection"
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
		svc := m.getMediaService()
		_, err = svc.Confirm(c.Request.Context(), user.ID, assetId)
		if err != nil {
			mapAssetError(c, err)
			return
		}
		view, err := svc.GetAsset(c.Request.Context(), user.ID, assetId)
		if err != nil {
			mapAssetError(c, err)
			return
		}
		status := http.StatusAccepted
		if view.Status == enum.READY {
			status = http.StatusOK
		}
		c.JSON(status, view)
	}
}
func (m *MediaAssetController) getMediaService() *service.AssetMediaService {
	repo := repository.NewAssetRepository(m.db)
	svc := service.NewAssetMediaService(repo, m.storageClient).WithAttachmentReads(m.attachmentReads).WithMessageUploads(m.messageUploads)
	return svc
}
