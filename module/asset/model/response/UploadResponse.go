package response

import (
	"Road-To-Destination-BE/module/objectStorage"

	"github.com/google/uuid"
)

type UploadResponse struct {
	objectStorage.SignedUpload
	AssetId uuid.UUID
}
