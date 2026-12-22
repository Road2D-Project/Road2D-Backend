package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/model/request"
	"Road-To-Destination-BE/module/authentication/model/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleConfirmCover godoc
// @Summary      Confirm cover upload
// @Description  Verifies the R2 object type and size, stores its key, and returns a one-hour viewing URL. path is the key returned by the sign call.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      request.ConfirmCoverRequest  true  "Object key"
// @Success      200   {object}  response.CoverURLResponse
// @Failure      400   {object}  share.ErrorResponse
// @Failure      401   {object}  share.ErrorResponse
// @Failure      409   {object}  share.ErrorResponse
// @Failure      413   {object}  share.ErrorResponse
// @Failure 500 {object} share.ErrorResponse
// @Router       /auth/user/cover/confirm [post]
func (ctrl AuthenticationController) HandleConfirmCover() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := middleware.GetCurrentUser(c)
		if user == nil {
			jsonError(c, http.StatusUnauthorized, "Unauthorized")
			return
		}
		var req request.ConfirmCoverRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			jsonBindError(c, err)
			return
		}
		viewURL, err := ctrl.coverImages().Confirm(c.Request.Context(), user.ID.String(), req.Path)
		if err != nil {
			mapImageError(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.JSON(http.StatusOK, response.CoverURLResponse{URL: viewURL})
	}
}
