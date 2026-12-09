package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/asset/model/request"
	"Road-To-Destination-BE/module/share"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleUploadAsset  Create request sign asset with pending status and gain asset and url
// @Summary Handle upload asset request
// @Description access_support=message requires conversationId and current active Trip membership. The resulting asset is reserved for that conversation; Post/Comment uploads carry no conversationId.
// @Tags asset
// @Produce json
// @Security BearerAuth
// @Param body body request.UploadRequest true "upload request"
// @Success 200 {object} response.UploadResponse
// @Failure 400,401,403,404,409,413,429,503 {object} share.ErrorResponse
// @Router /assets/upload [post]
func (m *MediaAssetController) HandleUploadAsset() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := middleware.GetCurrentUser(c)
		if user == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Unauthorized"))
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024)
		var uploadRequest request.UploadRequest
		if err := c.ShouldBindJSON(&uploadRequest); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				c.JSON(http.StatusRequestEntityTooLarge, share.NewError(http.StatusRequestEntityTooLarge, "upload request too large"))
				return
			}
			c.JSON(http.StatusBadRequest, share.NewError(http.StatusBadRequest, "invalid upload request"))
			return
		}
		asset, err := m.getMediaService().CreatePendingAsset(c.Request.Context(), user.ID, uploadRequest)
		if err != nil {
			mapAssetError(c, err)
			return
		}
		c.JSON(http.StatusOK, asset)
	}
}
