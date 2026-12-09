package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/poll/service"
	"Road-To-Destination-BE/module/share"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"io"
	"net/http"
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
func parsePathUUID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil || id == uuid.Nil {
		respondWithError(c, service.ErrInvalidInput)
		return uuid.Nil, false
	}
	return id, true
}
func decodeJSONBody(c *gin.Context, target any, allowEmpty bool) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if errors.Is(err, io.EOF) && allowEmpty {
		return true
	}
	if err == nil {
		var extra any
		if next := decoder.Decode(&extra); next != io.EOF {
			err = service.ErrInvalidInput
		}
	}
	if err == nil {
		return true
	}
	var oversized *http.MaxBytesError
	if errors.As(err, &oversized) {
		c.JSON(http.StatusRequestEntityTooLarge, share.NewError(http.StatusRequestEntityTooLarge, "poll request too large"))
	} else {
		respondWithError(c, service.ErrInvalidInput)
	}
	return false
}
func respondWithError(c *gin.Context, err error) {
	code, message := http.StatusServiceUnavailable, "Poll temporarily unavailable"
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		code, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, service.ErrNotFound):
		code, message = http.StatusNotFound, err.Error()
	case errors.Is(err, service.ErrForbidden):
		code, message = http.StatusForbidden, err.Error()
	case errors.Is(err, service.ErrConflict), errors.Is(err, service.ErrClosed), errors.Is(err, service.ErrIdempotencyConflict):
		code, message = http.StatusConflict, err.Error()
	}
	c.JSON(code, share.NewError(code, message))
}
