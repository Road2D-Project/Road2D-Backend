package request

import (
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type UploadRequest struct {
	ConversationID *uuid.UUID `json:"conversationId,omitempty" swaggertype:"string" format:"uuid"`
	ContentType    string     `json:"contentType" binding:"required"`
	AssetName      string     `json:"assetName" binding:"required"`
	SizeBytes      int64      `json:"sizeBytes" binding:"required,gt=0"`
	// Ignored for ownership; the service uses the authenticated user ID.
	UploaderId *uuid.UUID `json:"uploaderId,omitempty" swaggerignore:"true"`
	// Ignored legacy fields. Only a parent content transaction can attach/order an asset.
	ReferenceId    *uuid.UUID         `json:"referenceId,omitempty" swaggerignore:"true"`
	OrderInStorage *int               `json:"orderInStorage,omitempty" swaggerignore:"true"`
	AccessSupport  *enum.AssetSupport `json:"access_support" binding:"required" swaggertype:"string" enums:"comment,post,message"`
}
