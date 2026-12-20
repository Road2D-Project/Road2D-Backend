package request

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type UpdatePostRequest struct {
	Archived          common.Optional[bool]                     `json:"archived" swaggertype:"boolean"`
	RecruitmentType   common.Optional[enum.PostRecruitmentType] `json:"recruitmentType" swaggertype:"string" enums:"driver,passenger,group"`
	TripDisplayFields common.Optional[[]enum.TripDisplayField]  `json:"tripDisplayFields" swaggertype:"array,string" enums:"status,totalDistance,startTime,endTime,routeEndpoints,note"`

	ExpectedRevision int64                              `json:"expectedRevision" binding:"required,min=1"`
	Body             common.Optional[string]            `json:"body" swaggertype:"string"`
	Audience         common.Optional[enum.PostAudience] `json:"audience" swaggertype:"string" enums:"authenticated,followers,private"`
	TripID           common.Optional[uuid.UUID]         `json:"tripId" swaggertype:"string" format:"uuid" extensions:"x-nullable"`
	LocationID       common.Optional[uuid.UUID]         `json:"locationId" swaggertype:"string" format:"uuid" extensions:"x-nullable"`
	AssetIDs         common.Optional[[]uuid.UUID]       `json:"assetIds" swaggertype:"array,string"`
}
