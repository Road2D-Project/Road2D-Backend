package httpx

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"
	"github.com/gin-gonic/gin"
)

func ParsePostTypeQuery(c *gin.Context) (*enum.PostType, bool) {
	values, present := c.Request.URL.Query()["type"]
	if !present {
		return nil, true
	}
	if len(values) != 1 {
		RespondWithError(c, common.ErrInvalidInput)
		return nil, false
	}
	postType, err := enum.PostTypeString(values[0])
	if err != nil {
		RespondWithError(c, common.ErrInvalidInput)
		return nil, false
	}
	return &postType, true
}
