package request

import "github.com/google/uuid"

type CreateCommentRequest struct {
	ClientOperationID uuid.UUID   `json:"clientOperationId" binding:"required" swaggertype:"string" format:"uuid"`
	ParentCommentID   *uuid.UUID  `json:"parentCommentId" swaggertype:"string" format:"uuid"`
	Body              string      `json:"body" binding:"required,max=2000"`
	AssetIDs          []uuid.UUID `json:"assetIds" swaggertype:"array,string"`
}
