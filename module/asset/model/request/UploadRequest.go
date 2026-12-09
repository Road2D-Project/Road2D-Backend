package request

import (
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type UploadRequest struct {
	ContentType string `json:"contentType" binding:"required"`
	AssetName   string `json:"assetName" binding:"required"`
	SizeBytes   int64  `json:"sizeBytes" binding:"required,gt=0"`
	// Ignored for ownership; the service uses the authenticated user ID.
	UploaderId     *uuid.UUID         `json:"uploaderId,omitempty" swaggerignore:"true"`
	ReferenceId    *uuid.UUID         `json:"referenceId,omitempty"`
	OrderInStorage *int               `json:"orderInStorage,omitempty"`
	AccessSupport  *enum.AssetSupport `json:"access_support" binding:"required" swaggertype:"string" enums:"comment,post,message"`
}
