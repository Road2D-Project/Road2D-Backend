package common

import "github.com/google/uuid"

type MediaAssetView struct {
	AssetID     uuid.UUID `json:"assetId"`
	URL         string    `json:"url"`
	AssetName   string    `json:"assetName"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
	Position    int       `json:"position"`
}
