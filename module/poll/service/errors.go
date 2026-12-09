package service

import "errors"

var (
	ErrInvalidInput        = errors.New("invalid poll input")
	ErrNotFound            = errors.New("poll or conversation not found")
	ErrForbidden           = errors.New("poll action forbidden")
	ErrConflict            = errors.New("poll state conflict")
	ErrClosed              = errors.New("poll is closed or its deadline has passed")
	ErrIdempotencyConflict = errors.New("clientMessageId was used with different content")
	ErrUnavailable         = errors.New("poll temporarily unavailable")
)
