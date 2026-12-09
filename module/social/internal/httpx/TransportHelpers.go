package httpx

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/share"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type WriteLimiter interface{ RequireLimiter() gin.HandlerFunc }

func ApplyWriteRateLimit(limiter WriteLimiter, handler gin.HandlerFunc) []gin.HandlerFunc {
	if limiter == nil {
		return []gin.HandlerFunc{handler}
	}
	return []gin.HandlerFunc{limiter.RequireLimiter(), handler}
}
func DisableResponseCaching() gin.HandlerFunc {
	return func(c *gin.Context) { c.Header("Cache-Control", "private, no-store"); c.Next() }
}
func RequireCurrentUserID(c *gin.Context) (uuid.UUID, bool) {
	user := middleware.GetCurrentUser(c)
	if user == nil || user.ID == uuid.Nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Unauthorized"))
		return uuid.Nil, false
	}
	return user.ID, true
}
func ParsePathUUID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil || id == uuid.Nil {
		RespondWithError(c, common2.ErrInvalidInput)
		return uuid.Nil, false
	}
	return id, true
}
func ParseOptionalQueryUUID(c *gin.Context, name string) (*uuid.UUID, bool) {
	values, present := c.Request.URL.Query()[name]
	if !present {
		return nil, true
	}
	if len(values) != 1 {
		RespondWithError(c, common2.ErrInvalidInput)
		return nil, false
	}
	id, err := uuid.Parse(values[0])
	if err != nil || id == uuid.Nil {
		RespondWithError(c, common2.ErrInvalidInput)
		return nil, false
	}
	return &id, true
}
func ParsePaginationQuery(c *gin.Context) (common2.PageQuery, bool) {
	page := common2.PageQuery{Limit: common2.DefaultLimit, Cursor: c.Query("cursor")}
	for _, name := range []string{"limit", "cursor"} {
		if len(c.Request.URL.Query()[name]) > 1 {
			RespondWithError(c, common2.ErrInvalidInput)
			return page, false
		}
	}
	if raw, present := c.GetQuery("limit"); present {
		value, err := strconv.Atoi(raw)
		if err != nil {
			RespondWithError(c, common2.ErrInvalidInput)
			return page, false
		}
		page.Limit = value
	}
	if _, present := c.Request.URL.Query()["limit"]; present && c.Query("limit") == "" {
		RespondWithError(c, common2.ErrInvalidInput)
		return page, false
	}
	if err := common2.ValidatePage(page); err != nil {
		RespondWithError(c, err)
		return page, false
	}
	return page, true
}
func DecodeJSONBody(c *gin.Context, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if err == nil {
		var extra any
		if next := decoder.Decode(&extra); next != io.EOF {
			err = next
			if err == nil {
				err = common2.ErrInvalidInput
			}
		}
	}
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.JSON(http.StatusRequestEntityTooLarge, share.NewError(http.StatusRequestEntityTooLarge, "social request too large"))
	} else {
		RespondWithError(c, common2.ErrInvalidInput)
	}
	return false
}
func ValidateEmptyBody(c *gin.Context) bool {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, share.NewError(http.StatusRequestEntityTooLarge, "social request too large"))
		} else {
			RespondWithError(c, common2.ErrInvalidInput)
		}
		return false
	}
	body = bytes.TrimSpace(body)
	if len(body) != 0 && !bytes.Equal(body, []byte("{}")) {
		RespondWithError(c, common2.ErrInvalidInput)
		return false
	}
	return true
}
func RespondWithError(c *gin.Context, err error) {
	status, message := http.StatusServiceUnavailable, "Social temporarily unavailable"
	switch {
	case errors.Is(err, common2.ErrInvalidInput), errors.Is(err, common2.ErrInvalidCursor):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, common2.ErrNotFound):
		status, message = http.StatusNotFound, common2.ErrNotFound.Error()
	case errors.Is(err, common2.ErrForbidden):
		status, message = http.StatusForbidden, common2.ErrForbidden.Error()
	case errors.Is(err, common2.ErrConflict), errors.Is(err, common2.ErrIdempotencyConflict), errors.Is(err, common2.ErrTargetDeleted):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, common2.ErrMediaUnavailable):
		message = common2.ErrMediaUnavailable.Error()
	}
	c.JSON(status, share.NewError(status, message))
}
