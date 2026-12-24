package httpx

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"github.com/gin-gonic/gin"
)

func ParseAvailableQuery(c *gin.Context) (bool, bool) {
	values, exists := c.Request.URL.Query()["available"]
	if !exists {
		return false, true
	}
	if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
		RespondWithError(c, common.ErrInvalidInput)
		return false, false
	}
	return values[0] == "true", true
}
