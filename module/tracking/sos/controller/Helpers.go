package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/tracking/sos/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func requireActor(c *gin.Context) (uuid.UUID, bool) {
	c.Header("Cache-Control", "private, no-store")
	actor := middleware.GetCurrentUser(c)
	if actor == nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Unauthorized"))
		return uuid.Nil, false
	}
	return actor.ID, true
}

func parseID(c *gin.Context, key string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(key))
	if err != nil || id == uuid.Nil {
		respondError(c, service.ErrInvalidInput)
		return uuid.Nil, false
	}
	return id, true
}

func decodeBody(c *gin.Context, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if err == nil {
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			err = service.ErrInvalidInput
		}
	}
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			c.JSON(http.StatusRequestEntityTooLarge, share.NewError(http.StatusRequestEntityTooLarge, "SOS request too large"))
		} else {
			respondError(c, service.ErrInvalidInput)
		}
		return false
	}
	return true
}

func respondError(c *gin.Context, err error) {
	status, text := http.StatusServiceUnavailable, "SOS temporarily unavailable"
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		status, text = http.StatusBadRequest, err.Error()
	case errors.Is(err, service.ErrForbidden):
		status, text = http.StatusForbidden, err.Error()
	case errors.Is(err, service.ErrTripNotFound), errors.Is(err, service.ErrNotFound):
		status, text = http.StatusNotFound, err.Error()
	case errors.Is(err, service.ErrConflict), errors.Is(err, service.ErrIdempotencyConflict), errors.Is(err, service.ErrNotActive), errors.Is(err, service.ErrTripNotRunning):
		status, text = http.StatusConflict, err.Error()
	}
	c.JSON(status, share.NewError(status, text))
}
