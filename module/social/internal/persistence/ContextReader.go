package persistence

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/post/model/response"
	"Road-To-Destination-BE/module/trip/route"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TripSummary is Social's read contract, not a Trip persistence entity.
type TripSummary struct {
	TotalDistance       float64
	StartTime, EndTime  *time.Time
	Note                string
	Visibility          bool
	MemberLimit         int
	ActiveMemberCount   int
	ViewerIsParticipant bool
	Origin, Destination *route.Endpoint

	ID     uuid.UUID
	Name   string
	Status enum.TripStatus
}

type TripSummaryReader interface {
	GetVisibleTripSummaries(context.Context, uuid.UUID, []uuid.UUID) ([]TripSummary, error)
}

type CatalogLocationReader interface {
	GetVerifiedCatalogLocations(context.Context, []uuid.UUID) ([]common.CatalogLocation, error)
}

type PostContextReader interface {
	TripSummaryReader
	CatalogLocationReader
}

type PostAssetReader interface {
	ListPostAssets(context.Context, []uuid.UUID) (map[uuid.UUID][]response.PostAssetResponse, error)
}

// ContextReaderFactory binds integrations to the current read snapshot. This
// infrastructure capability is never passed to application/domain services.
type ContextReaderFactory func(*gorm.DB) PostContextReader
