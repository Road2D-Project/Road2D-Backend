package service

import "errors"

var (
	ErrInvalidInput         = errors.New("invalid asset input")
	ErrAssetNotFound        = errors.New("asset not found")
	ErrAssetConflict        = errors.New("asset state conflict")
	ErrLegacyAsset          = errors.New("asset has no stored object path; request a new upload")
	ErrMetadataMismatch     = errors.New("uploaded file does not match declared content type or size")
	ErrUploadQuota          = errors.New("asset upload quota exceeded")
	ErrInvalidMedia         = errors.New("media failed byte, format, codec or duration inspection")
	ErrInspectorUnavailable = errors.New("media inspector unavailable")
)
