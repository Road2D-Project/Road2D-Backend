package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	conversationModel "Road-To-Destination-BE/module/conversation/model"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/route"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// TripListRow is the internal projection shared by server-selected list scopes.
type TripListRow struct {
	Trip        model.Trip      `gorm:"embedded"`
	Role        enum.TripRole   `gorm:"column:member_role"`
	Hidden      bool            `gorm:"column:member_hidden"`
	Origin      *route.Endpoint `gorm:"-"`
	Destination *route.Endpoint `gorm:"-"`
}

// ActiveTripByUser retains the existing repository consumer contract.
type ActiveTripByUser = TripListRow

type TripRepository struct {
	db        *gorm.DB
	lifecycle TripAccessLifecycle
}

func NewTripRepository(db *gorm.DB) *TripRepository {
	return &TripRepository{db: db}
}

func (r *TripRepository) CreateTripWithMembers(ctx context.Context, trip *model.Trip, members []model.TripMember, main *model.InitialMainBranch) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(trip).Error; err != nil {
			if idempotencyKeyTaken(err) {
				return ErrIdempotencyKeyTaken
			}
			return err
		}
		for i := range members {
			members[i].TripID = trip.ID
		}
		if len(members) == 0 {
			return ErrUserNotTripMember
		}
		if err := tx.Create(&members).Error; err != nil {
			return err
		}
		// Every trip starts with an empty draft inbox. A reviewed main branch is optional.
		if err := tx.Create(model.NewDraftBranch(trip.ID)).Error; err != nil {
			return err
		}
		if err := insertInitialMainBranch(tx, trip, main); err != nil {
			return err
		}
		// Create/fork must never commit a trip without its conversation.
		return tx.Create(conversationModel.NewConversation(trip.ID)).Error
	})
}

// insertInitialMainBranch forks the reviewed pins onto one main branch and
// stores the hops the caller already reviewed. A nil branch leaves only the draft.
func insertInitialMainBranch(tx *gorm.DB, trip *model.Trip, main *model.InitialMainBranch) error {
	if main == nil {
		return nil
	}
	if err := tx.Omit("Location").Create(&main.Destinations).Error; err != nil {
		return err
	}
	built, err := model.BuildTripBranches(trip, model.BranchGraph{main.Destinations}, []bool{false})
	if err != nil {
		return err
	}
	branch := built[0]
	branch.ID = uuid.New()
	branch.Trip = nil
	branch.SplitFrom = nil
	branch.MergeTo = nil
	for i := range branch.Stops {
		branch.Stops[i].TripBranchID = branch.ID
		branch.Stops[i].Destination = nil
		branch.Stops[i].TripBranch = nil
	}
	if err := tx.Omit("Trip", "SplitFrom", "MergeTo", "Stops.Destination", "Stops.TripBranch").Create(&branch).Error; err != nil {
		return err
	}
	if len(main.Travels) == 0 {
		return nil
	}
	for i := range main.Travels {
		main.Travels[i].TripID = trip.ID
	}
	return tx.Omit("Trip", "FromDestination", "ToDestination", "Leg").Create(&main.Travels).Error
}

func (r *TripRepository) FindTripByID(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	var trip model.Trip
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&trip).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTripNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := loadTripDistance(ctx, r.db, &trip); err != nil {
		return nil, err
	}
	return &trip, nil
}

func (r *TripRepository) FindTripByOwnerIdempotencyKey(ctx context.Context, ownerID uuid.UUID, key string) (*model.Trip, error) {
	var trip model.Trip
	err := r.db.WithContext(ctx).Where("owner_id = ? AND idempotency_key = ?", ownerID, key).First(&trip).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTripNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := loadTripDistance(ctx, r.db, &trip); err != nil {
		return nil, err
	}
	return &trip, nil
}

func idempotencyKeyTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "idempotency")
}

func (r *TripRepository) FindTripByInviteToken(ctx context.Context, token string) (*model.Trip, error) {
	var trip model.Trip
	err := r.db.WithContext(ctx).Where("invite_token = ?", token).First(&trip).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInviteNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := loadTripDistance(ctx, r.db, &trip); err != nil {
		return nil, err
	}
	return &trip, nil
}

// CompleteTrip records the leader's lock and freezes that trip's travels together.
func (r *TripRepository) CompleteTrip(ctx context.Context, id uuid.UUID) error {
	if r == nil || r.db == nil {
		return ErrInternalServerError
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		result := tx.Model(&model.Trip{}).Where("id = ?", id).Updates(map[string]any{
			"status":     enum.TripCompleted,
			"updated_at": now,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrTripNotFound
		}
		return freezeTravels(tx, id, now)
	})
}

func (r *TripRepository) UpdateTripInfo(ctx context.Context, id uuid.UUID, updates map[string]any) error {
	if len(updates) == 0 {
		return ErrNoTripUpdate
	}
	result := r.db.WithContext(ctx).Model(&model.Trip{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrTripNotFound
	}
	return nil
}

func (r *TripRepository) UpdateInviteToken(ctx context.Context, id uuid.UUID, token string) error {
	result := r.db.WithContext(ctx).Model(&model.Trip{}).Where("id = ?", id).Update("invite_token", token)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrTripNotFound
	}
	return nil
}

func (r *TripRepository) DeleteTrip(ctx context.Context, id uuid.UUID) error {
	return r.deleteWithAccess(ctx, id)
}

func (r *TripRepository) ListPublicTrips(ctx context.Context, limit int) ([]model.Trip, error) {
	rows, err := r.ListTrips(ctx, model.TripListQuery{Scope: model.PublicTripsScope, Limit: limit})
	if err != nil {
		return nil, err
	}
	trips := make([]model.Trip, 0, len(rows))
	for _, row := range rows {
		trips = append(trips, row.Trip)
	}
	return trips, nil
}

func (r *TripRepository) ListActiveTripByUser(ctx context.Context, userID uuid.UUID) ([]ActiveTripByUser, error) {
	return r.ListTrips(ctx, model.TripListQuery{Scope: model.MyTripsScope, UserID: userID})
}
