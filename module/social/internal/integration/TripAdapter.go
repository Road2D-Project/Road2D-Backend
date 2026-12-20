package integration

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/persistence"
	"Road-To-Destination-BE/module/social/post/service"
	tripAccess "Road-To-Destination-BE/module/trip/access"
	"context"
	"errors"
	"github.com/google/uuid"
)

// TripSource is the public Trip API consumed by this integration adapter.
// Only this adapter translates Trip results/errors into Social contracts.
type TripSource interface {
	LockAttachment(context.Context, uuid.UUID, uuid.UUID) error
	LockRecruitment(context.Context, uuid.UUID, uuid.UUID) error
	LockCatalogLocation(context.Context, uuid.UUID) error
	ReadTrips(context.Context, uuid.UUID, []uuid.UUID) ([]tripAccess.TripCard, error)
	ReadLocations(context.Context, []uuid.UUID) ([]tripAccess.CatalogCard, error)
}

type TripAdapter struct{ source TripSource }

var (
	_ service.ContextLinks          = (*TripAdapter)(nil)
	_ persistence.PostContextReader = (*TripAdapter)(nil)
)

func NewTripAdapter(source TripSource) *TripAdapter { return &TripAdapter{source: source} }

func (a *TripAdapter) ValidateAndLockTripAttachment(ctx context.Context, actor, id uuid.UUID) error {
	return mapTripError(a.source.LockAttachment(ctx, actor, id))
}

func (a *TripAdapter) ValidateAndLockCatalogLocation(ctx context.Context, id uuid.UUID) error {
	return mapTripError(a.source.LockCatalogLocation(ctx, id))
}

func (a *TripAdapter) GetVisibleTripSummaries(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) ([]persistence.TripSummary, error) {
	rows, err := a.source.ReadTrips(ctx, viewer, ids)
	if err != nil {
		return nil, mapTripError(err)
	}
	summaries := make([]persistence.TripSummary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, persistence.TripSummary{ID: row.ID, Name: row.Name, Status: row.Status,
			TotalDistance: row.TotalDistance, StartTime: row.StartTime, EndTime: row.EndTime, Note: row.Note, Visibility: row.Visibility, MemberLimit: row.MemberLimit, ActiveMemberCount: row.ActiveMemberCount, ViewerIsParticipant: row.ViewerIsParticipant, Origin: row.Origin, Destination: row.Destination})
	}
	return summaries, nil
}

func (a *TripAdapter) GetVerifiedCatalogLocations(ctx context.Context, ids []uuid.UUID) ([]common.CatalogLocation, error) {
	rows, err := a.source.ReadLocations(ctx, ids)
	if err != nil {
		return nil, mapTripError(err)
	}
	locations := make([]common.CatalogLocation, 0, len(rows))
	for _, row := range rows {
		locations = append(locations, common.CatalogLocation{ID: row.ID, Name: row.Name, Lat: row.Lat, Lng: row.Lng})
	}
	return locations, nil
}

func mapTripError(err error) error {
	if errors.Is(err, tripAccess.ErrRecruitmentClosed) {
		return common.ErrConflict
	}
	if errors.Is(err, tripAccess.ErrContextNotFound) {
		return common.ErrNotFound
	}
	return err
}

func (a *TripAdapter) ValidateAndLockRecruitmentTrip(ctx context.Context, actor, id uuid.UUID) error {
	return mapTripError(a.source.LockRecruitment(ctx, actor, id))
}
