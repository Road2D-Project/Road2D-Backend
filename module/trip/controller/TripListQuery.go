package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func bindTripListQuery(c *gin.Context, target any, allowHidden bool) bool {
	for name, values := range c.Request.URL.Query() {
		allowed := name == "sortBy" || name == "sortOrder" || name == "q" || (allowHidden && (name == "hidden" || name == "status" || name == "timePhase" || name == "limit" || name == "cursor"))
		if !allowed {
			jsonError(c, http.StatusBadRequest, "unsupported trip list query parameter: "+name)
			return false
		}
		if len(values) != 1 {
			jsonError(c, http.StatusBadRequest, "duplicate "+name+" query parameter")
			return false
		}
		if (name == "limit" || name == "cursor") && values[0] == "" {
			jsonError(c, http.StatusBadRequest, "empty "+name)
			return false
		}
	}
	if err := c.ShouldBindQuery(target); err != nil {
		jsonBindError(c, err)
		return false
	}
	return true
}
