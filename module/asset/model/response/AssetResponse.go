package response

import (
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"time"
)

// AssetResponse contains owner-visible metadata, never permanent storage keys.
type AssetResponse struct {
	AssetID     uuid.UUID        `json:"assetId"`
	AssetName   string           `json:"assetName"`
	ContentType string           `json:"contentType"`
	SizeBytes   int64            `json:"sizeBytes"`
	Status      enum.AssetStatus `json:"status" swaggertype:"string"`
	URL         string           `json:"url,omitempty"`
	CreatedTime time.Time        `json:"createdTime"`
}
