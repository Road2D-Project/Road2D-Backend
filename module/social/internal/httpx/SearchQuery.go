package httpx

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"github.com/gin-gonic/gin"
)

func ParseSearchQuery(c *gin.Context) (string, bool) {
	values, present := c.Request.URL.Query()["q"]
	if !present {
		return "", true
	}
	if len(values) != 1 {
		RespondWithError(c, common.ErrInvalidInput)
		return "", false
	}
	return values[0], true
}
