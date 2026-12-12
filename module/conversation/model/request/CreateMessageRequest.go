package request

import "github.com/google/uuid"

type CreateMessageRequest struct {
	ClientMessageID  uuid.UUID   `json:"clientMessageId" binding:"required" swaggertype:"string" format:"uuid"`
	Text             string      `json:"text" binding:"max=4000"`
	AssetIDs         []uuid.UUID `json:"assetIds" swaggertype:"array,string"`
	ReplyToMessageID *uuid.UUID  `json:"replyToMessageId,omitempty"`
}
