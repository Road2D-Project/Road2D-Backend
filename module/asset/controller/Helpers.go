package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/objectStorage"
	"Road-To-Destination-BE/module/share"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
)

func mapAssetError(c *gin.Context, err error) {
	status, message := http.StatusServiceUnavailable, "Asset temporarily unavailable"
	switch {
	case errors.Is(err, service.ErrUploadQuota):
		status, message = http.StatusTooManyRequests, err.Error()
	case errors.Is(err, service.ErrAssetNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, service.ErrInvalidInput), errors.Is(err, objectStorage.ErrInvalidSize), errors.Is(err, objectStorage.ErrUnsupportedType), errors.Is(err, objectStorage.ErrInvalidObjectPath):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, objectStorage.ErrFileTooLarge):
		status, message = http.StatusRequestEntityTooLarge, err.Error()
	case errors.Is(err, service.ErrAssetConflict), errors.Is(err, service.ErrLegacyAsset), errors.Is(err, service.ErrMetadataMismatch), errors.Is(err, objectStorage.ErrNotUploaded):
		status, message = http.StatusConflict, err.Error()
	}
	c.JSON(status, share.NewError(status, message))
}

func parseOwnedAssetRequest(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	c.Header("Cache-Control", "private, no-store")
	user := middleware.GetCurrentUser(c)
	if user == nil || user.ID == uuid.Nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Unauthorized"))
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(c.Param("assetsId"))
	if err != nil || id == uuid.Nil {
		mapAssetError(c, service.ErrInvalidInput)
		return uuid.Nil, uuid.Nil, false
	}
	return user.ID, id, true
}
