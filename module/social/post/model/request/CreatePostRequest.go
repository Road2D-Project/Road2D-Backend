package request

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type CreatePostRequest struct {
	ClientOperationID uuid.UUID               `json:"clientOperationId" binding:"required" swaggertype:"string" format:"uuid"`
	Body              common.Optional[string] `json:"body" swaggertype:"string"`
	Audience          *enum.PostAudience      `json:"audience" binding:"required" swaggertype:"string" enums:"authenticated,followers,private"`
	TripID            *uuid.UUID              `json:"tripId" swaggertype:"string" format:"uuid"`
	LocationID        *uuid.UUID              `json:"locationId" swaggertype:"string" format:"uuid"`
	AssetIDs          []uuid.UUID             `json:"assetIds" swaggertype:"array,string"`
}
