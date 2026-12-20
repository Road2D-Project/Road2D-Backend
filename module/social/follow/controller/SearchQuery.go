package controller

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/httpx"
	"github.com/gin-gonic/gin"
)

func parseFollowSearch(c *gin.Context) (string, bool) {
	if len(c.Request.URL.Query()["q"]) > 1 {
		httpx.RespondWithError(c, common.ErrInvalidInput)
		return "", false
	}
	return c.Query("q"), true
}
