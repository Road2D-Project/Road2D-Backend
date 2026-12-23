package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func bindTripListQuery(c *gin.Context, target any, allowHidden bool) bool {
	for name, values := range c.Request.URL.Query() {
		allowed := name == "sortBy" || name == "sortOrder" || (allowHidden && name == "hidden") || (!allowHidden && name == "q")
		if !allowed {
			jsonError(c, http.StatusBadRequest, "unsupported trip list query parameter: "+name)
			return false
		}
		if len(values) != 1 {
			jsonError(c, http.StatusBadRequest, "duplicate "+name+" query parameter")
			return false
		}
	}
	if err := c.ShouldBindQuery(target); err != nil {
		jsonBindError(c, err)
		return false
	}
	return true
}
