package request

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type CreatePostRequest struct {
	Type              enum.PostType             `json:"type" swaggertype:"string" enums:"normal,recruitment,trip"`
	RecruitmentType   *enum.PostRecruitmentType `json:"recruitmentType" swaggertype:"string" enums:"driver,passenger,group"`
	TripDisplayFields []enum.TripDisplayField   `json:"tripDisplayFields" swaggertype:"array,string" enums:"status,totalDistance,startTime,endTime,routeEndpoints,note"`

	ClientOperationID uuid.UUID               `json:"clientOperationId" binding:"required" swaggertype:"string" format:"uuid"`
	Body              common.Optional[string] `json:"body" swaggertype:"string"`
	Audience          *enum.PostAudience      `json:"audience" binding:"required" swaggertype:"string" enums:"authenticated,followers,private"`
	TripID            *uuid.UUID              `json:"tripId" swaggertype:"string" format:"uuid"`
	LocationID        *uuid.UUID              `json:"locationId" swaggertype:"string" format:"uuid"`
	AssetIDs          []uuid.UUID             `json:"assetIds" swaggertype:"array,string"`
}
