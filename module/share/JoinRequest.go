package share

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

// JoinRequest carries an optional introduction for the staff reviewing a request.
type JoinRequest struct {
	Message Optional[string] `json:"message" swaggertype:"string" maxLength:"500"`
}

var ErrInvalidJoinMessage = errors.New("message must be text with at most 500 characters")

func CleanJoinMessage(message string) (string, error) {
	message = strings.TrimSpace(message)
	if !utf8.ValidString(message) || utf8.RuneCountInString(message) > 500 || strings.ContainsRune(message, 0) {
		return "", ErrInvalidJoinMessage
	}
	return message, nil
}

// DecodeJoinMessage accepts an empty body for existing clients.
func DecodeJoinMessage(c *gin.Context) (string, bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	decoder.DisallowUnknownFields()
	var request *JoinRequest
	err := decoder.Decode(&request)
	if errors.Is(err, io.EOF) {
		return "", true
	}
	if err != nil || request == nil || request.Message.Null {
		c.AbortWithStatusJSON(http.StatusBadRequest, NewError(http.StatusBadRequest, ErrInvalidJoinMessage.Error()))
		return "", false
	}
	var extra any
	if err = decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		c.AbortWithStatusJSON(http.StatusBadRequest, NewError(http.StatusBadRequest, "expected one JSON object"))
		return "", false
	}
	message, err := CleanJoinMessage(request.Message.Value)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, NewError(http.StatusBadRequest, err.Error()))
		return "", false
	}
	return message, true
}
