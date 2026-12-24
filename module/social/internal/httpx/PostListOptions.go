package httpx

import (
	"strconv"

	"Road-To-Destination-BE/module/social/internal/common"
	"github.com/gin-gonic/gin"
)

func ParsePostListOptions(c *gin.Context) (common.PostListOptions, bool) {
	var out common.PostListOptions
	params := c.Request.URL.Query()
	invalid := func() (common.PostListOptions, bool) {
		RespondWithError(c, common.ErrInvalidInput)
		return common.PostListOptions{}, false
	}
	for _, name := range []string{"sortBy", "sortOrder", "minDistanceM", "maxDistanceM", "minDays", "maxDays"} {
		values, exists := params[name]
		if !exists {
			continue
		}
		if len(values) != 1 || values[0] == "" {
			return invalid()
		}
		switch name {
		case "sortBy":
			out.SortBy = values[0]
		case "sortOrder":
			out.SortOrder = values[0]
		case "minDistanceM", "maxDistanceM":
			value, err := strconv.ParseFloat(values[0], 64)
			if err != nil {
				return invalid()
			}
			if name == "minDistanceM" {
				out.MinDistanceM = &value
			} else {
				out.MaxDistanceM = &value
			}
		case "minDays", "maxDays":
			value, err := strconv.Atoi(values[0])
			if err != nil {
				return invalid()
			}
			if name == "minDays" {
				out.MinDays = &value
			} else {
				out.MaxDays = &value
			}
		}
	}
	if out.Validate() != nil {
		return invalid()
	}
	return out, true
}
