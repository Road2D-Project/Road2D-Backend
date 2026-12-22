package controller

import (
	"Road-To-Destination-BE/middleware"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandleDeleteCover godoc
// @Summary      Delete cover
// @Description  Removes the stored cover from Storage, then clears coverUrl.
// @Tags         auth
// @Security     BearerAuth
// @Success      204  "Deleted"
// @Failure      401  {object}  share.ErrorResponse
// @Failure 500 {object} share.ErrorResponse
// @Router       /auth/user/cover [delete]
func (ctrl AuthenticationController) HandleDeleteCover() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := middleware.GetCurrentUser(c)
		if user == nil {
			jsonError(c, http.StatusUnauthorized, "Unauthorized")
			return
		}
		if err := ctrl.coverImages().Delete(c.Request.Context(), user.ID.String()); err != nil {
			mapImageError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
