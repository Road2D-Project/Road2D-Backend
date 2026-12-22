package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/model/response"
	"Road-To-Destination-BE/module/authentication/repository"
	"Road-To-Destination-BE/module/objectStorage"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// HandleRequestCover godoc
// @Summary      Sign cover upload
// @Description  Returns a private R2 upload URL and required headers. PUT the raw image bytes, then confirm with path. PNG, JPEG, and WebP only; default maximum 50 MB.
// @Tags         auth
// @Produce      json
// @Security     BearerAuth
// @Param        contentType  query     string  true  "Image content type"
// @Param        sizeBytes    query     int64   true  "Exact file size in bytes"
// @Success      200          {object}  response.CoverUploadResponse
// @Failure      400          {object}  share.ErrorResponse
// @Failure      401          {object}  share.ErrorResponse
// @Failure      413          {object}  share.ErrorResponse
// @Failure 500 {object} share.ErrorResponse
// @Router       /auth/user/cover [post]
func (ctrl AuthenticationController) HandleRequestCover() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := middleware.GetCurrentUser(c)
		if user == nil {
			jsonError(c, http.StatusUnauthorized, "Unauthorized")
			return
		}
		sizeBytes, err := strconv.ParseInt(c.Query("sizeBytes"), 10, 64)
		if err != nil {
			mapImageError(c, objectStorage.ErrInvalidSize)
			return
		}
		signed, err := ctrl.coverImages().RequestUpload(c.Request.Context(), user.ID.String(), c.Query("contentType"), sizeBytes)
		if err != nil {
			mapImageError(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.JSON(http.StatusOK, response.CoverUploadResponse(signed))
	}
}

func (ctrl AuthenticationController) coverImages() *objectStorage.ImageService {
	return objectStorage.NewImageService(
		objectStorage.ProfileCoverNamespace,
		ctrl.storage,
		repository.NewUserCoverRepository(ctrl.db, ctrl.redisClient),
	)
}
