package service

import "errors"

var (
	ErrInvalidInput        = errors.New("invalid SOS request")
	ErrForbidden           = errors.New("SOS access denied")
	ErrTripNotFound        = errors.New("trip not found")
	ErrNotFound            = errors.New("SOS not found")
	ErrTripNotRunning      = errors.New("SOS can only be created or extended during an active trip")
	ErrNotActive           = errors.New("SOS is no longer active")
	ErrConflict            = errors.New("SOS version changed; reload and retry")
	ErrIdempotencyConflict = errors.New("clientMessageId was already used for a different SOS request")
)
