package repository

import "errors"

var (
	ErrNotFound            = errors.New("notification not found")
	ErrInvalidNotification = errors.New("notification requires recipient and actor")
)
