package common

import "errors"

var (
	ErrInvalidInput        = errors.New("invalid social input")
	ErrInvalidCursor       = errors.New("invalid social cursor")
	ErrNotFound            = errors.New("social resource not found")
	ErrForbidden           = errors.New("social action forbidden")
	ErrConflict            = errors.New("social revision or state conflict")
	ErrIdempotencyConflict = errors.New("clientOperationId already used with different content")
	ErrTargetDeleted       = errors.New("operationTargetDeleted")
	ErrMediaUnavailable    = errors.New("post media integration is not available")
)
