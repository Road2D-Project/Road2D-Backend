package userview

import (
	"net/http"

	"Road-To-Destination-BE/module/share"
	"github.com/gin-gonic/gin"
)

type AvatarResponse interface {
	AvatarTargets() []AvatarTarget
}

// Targets collects destinations from a slice without reflection or per-item DB
// reads. Pointer receivers refer to the original slice elements.
func Targets[T any](items []T) []AvatarTarget {
	var targets []AvatarTarget
	for i := range items {
		if response, ok := any(&items[i]).(AvatarResponse); ok {
			targets = append(targets, response.AvatarTargets()...)
		}
	}
	return targets
}

// WriteJSON supports both value and pointer DTOs, hydrating the actual value
// that will be serialized rather than a detached interface copy.
func WriteJSON[T any](c *gin.Context, status int, body T, avatars *AvatarResolver) {
	c.Header("Cache-Control", "private, no-store")
	response, ok := any(body).(AvatarResponse)
	if !ok {
		response, ok = any(&body).(AvatarResponse)
	}
	if ok {
		if err := avatars.Resolve(c.Request.Context(), response.AvatarTargets()); err != nil {
			c.JSON(http.StatusServiceUnavailable, share.NewError(http.StatusServiceUnavailable, "Profile images temporarily unavailable"))
			return
		}
	}
	c.JSON(status, body)
}
