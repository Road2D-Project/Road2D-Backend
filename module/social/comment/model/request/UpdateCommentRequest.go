package request

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"github.com/google/uuid"
)

type UpdateCommentRequest struct {
	ExpectedRevision int64                        `json:"expectedRevision" binding:"required,min=1"`
	Body             common.Optional[string]      `json:"body" swaggertype:"string"`
	AssetIDs         common.Optional[[]uuid.UUID] `json:"assetIds" swaggertype:"array,string"`
}
