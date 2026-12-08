package persistence

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TripSummary is Social's read contract, not a Trip persistence entity.
type TripSummary struct {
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

// ContextReaderFactory binds integrations to the current read snapshot. This
// infrastructure capability is never passed to application/domain services.
type ContextReaderFactory func(*gorm.DB) PostContextReader
