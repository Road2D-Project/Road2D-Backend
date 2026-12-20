package service

import (
	"context"
	"github.com/google/uuid"
)

// TripAttachmentValidator is the capability Post needs, independent of how Trip
// stores membership. Implementations must participate in the Post transaction.
type TripAttachmentValidator interface {
	ValidateAndLockTripAttachment(context.Context, uuid.UUID, uuid.UUID) error
}

type CatalogLocationValidator interface {
	ValidateAndLockCatalogLocation(context.Context, uuid.UUID) error
}

type ContextLinks interface {
	ValidateAndLockRecruitmentTrip(context.Context, uuid.UUID, uuid.UUID) error
	TripAttachmentValidator
	CatalogLocationValidator
}
