package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	conversationModel "Road-To-Destination-BE/module/conversation/model"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// ActiveTripByUser is a trip plus the caller's role on that trip.
type ActiveTripByUser struct {
	Trip model.Trip
	Role enum.TripRole
}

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
	if limit <= 0 {
		limit = 50
	}
	var trips []model.Trip
	err := r.db.WithContext(ctx).
		Where("visibility = ?", true).
		Where("status = ?", enum.TripPlanning).
		Where("(SELECT COUNT(*) FROM trip_members m WHERE m.trip_id = trips.id AND m.status = ?) < trips.member_limit", enum.MembershipActive).
		Order("updated_at DESC").
		Limit(limit).
		Find(&trips).Error
	if err != nil {
		return nil, err
	}
	return trips, nil
}

func (r *TripRepository) ListActiveTripByUser(ctx context.Context, userID uuid.UUID) ([]ActiveTripByUser, error) {
	var members []model.TripMember
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND status = ?", userID, enum.MembershipActive).
		Find(&members).Error; err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return []ActiveTripByUser{}, nil
	}
	ids := make([]uuid.UUID, 0, len(members))
	roleByTrip := make(map[uuid.UUID]enum.TripRole, len(members))
	for _, m := range members {
		ids = append(ids, m.TripID)
		roleByTrip[m.TripID] = m.Role
	}
	var trips []model.Trip
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Order("updated_at DESC").Find(&trips).Error; err != nil {
		return nil, err
	}
	out := make([]ActiveTripByUser, 0, len(trips))
	for _, trip := range trips {
		out = append(out, ActiveTripByUser{Trip: trip, Role: roleByTrip[trip.ID]})
	}
	return out, nil
}
