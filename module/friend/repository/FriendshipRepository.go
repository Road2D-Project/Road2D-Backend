package repository

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	notifications "Road-To-Destination-BE/module/notification/repository"
	"context"
	"errors"

	"Road-To-Destination-BE/module/friend/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// searchCandidateCap bounds the SQL scan before the service ranks and cuts
// the list. Replace both this cap and the service limit with a cursor.
const searchCandidateCap = 100

type FriendshipRepository struct {
	db *gorm.DB
}

func NewFriendshipRepository(db *gorm.DB) *FriendshipRepository {
	return &FriendshipRepository{db: db}
}

func (r *FriendshipRepository) FindPair(ctx context.Context, a, b uuid.UUID) (*model.Friendship, error) {
	low, high := model.OrderedPair(a, b)
	var row model.Friendship
	err := r.db.WithContext(ctx).
		Where("user_low_id = ? AND user_high_id = ?", low, high).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *FriendshipRepository) Insert(ctx context.Context, row *model.Friendship) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(row).Error; err != nil {
			return err
		}
		if !row.Status.IsPending() {
			return nil
		}
		recipient := row.OtherUser(row.RequesterID)
		return notifications.Append(tx, recipient, row.RequesterID, notificationModel.FriendRequested, notificationModel.Data{UserID: &row.RequesterID})
	})
	if isUniqueViolation(err) {
		return ErrRequestAlreadySent
	}
	return err
}

func (r *FriendshipRepository) Save(ctx context.Context, row *model.Friendship) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old model.Friendship
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, "id = ?", row.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRequestNotFound
			}
			return err
		}
		if old.Status.IsAccepted() {
			return ErrAlreadyFriends
		}
		if row.Status.IsAccepted() && !old.Status.IsPending() {
			return ErrRequestNotFound
		}
		if !row.Status.IsPending() && (!old.Status.IsPending() || old.RequesterID != row.RequesterID) {
			return ErrRequestNotFound
		}
		if row.Status.IsPending() && old.Status.IsPending() {
			return ErrRequestAlreadySent
		}
		if err := tx.Model(&model.Friendship{}).Where("id = ?", row.ID).Updates(map[string]any{"status": row.Status, "requester_id": row.RequesterID}).Error; err != nil {
			return err
		}
		switch {
		case row.Status.IsAccepted():
			actor := old.OtherUser(old.RequesterID)
			return notifications.Append(tx, old.RequesterID, actor, notificationModel.FriendAccepted, notificationModel.Data{UserID: &actor})
		case row.Status.IsPending():
			actor := row.RequesterID
			return notifications.Append(tx, row.OtherUser(actor), actor, notificationModel.FriendRequested, notificationModel.Data{UserID: &actor})
		default:
			return nil
		}
	})
}

func (r *FriendshipRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&model.Friendship{}, "id = ?", id).Error
}

func (r *FriendshipRepository) ListAccepted(ctx context.Context, userID uuid.UUID) ([]FriendRow, error) {
	return r.listByStatus(ctx, userID, enum.FriendStatusAccepted, false, false, nil)
}

// ListAcceptedForTrip only reveals roster membership to an active member.
func (r *FriendshipRepository) ListAcceptedForTrip(ctx context.Context, userID, tripID uuid.UUID) ([]FriendRow, error) {
	var allowed bool
	if err := r.db.WithContext(ctx).Raw(`SELECT EXISTS(SELECT 1 FROM trip_members WHERE trip_id = ? AND user_id = ? AND status = 'active')`, tripID, userID).Scan(&allowed).Error; err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrUserNotFound
	}
	return r.listByStatus(ctx, userID, enum.FriendStatusAccepted, false, false, &tripID)
}

func (r *FriendshipRepository) ListPending(ctx context.Context, userID uuid.UUID, incoming bool) ([]FriendRow, error) {
	return r.listByStatus(ctx, userID, enum.FriendStatusPending, true, incoming, nil)
}

func (r *FriendshipRepository) listByStatus(ctx context.Context, userID uuid.UUID, status enum.FriendStatus, pendingOnly bool, incoming bool, excludeTripID *uuid.UUID) ([]FriendRow, error) {
	var scanned []friendScan
	other := "CASE WHEN f.user_low_id = ? THEN f.user_high_id ELSE f.user_low_id END"
	query := r.db.WithContext(ctx).
		Table("friendships AS f").
		Select(other+" AS user_id, u.username, u.display_name, f.status, f.requester_id", userID).
		Joins("JOIN users u ON u.id = "+other, userID).
		Where("f.status = ? AND (f.user_low_id = ? OR f.user_high_id = ?)", status.String(), userID, userID)
	if excludeTripID != nil {
		query = query.Where(`EXISTS (SELECT 1 FROM trip_members me WHERE me.trip_id = ? AND me.user_id = ? AND me.status = 'active') AND NOT EXISTS (SELECT 1 FROM trip_members tm WHERE tm.trip_id = ? AND tm.user_id = u.id AND tm.status IN ('active','pending','invited'))`, *excludeTripID, userID, *excludeTripID)
	}
	if pendingOnly && incoming {
		query = query.Where("f.requester_id <> ?", userID)
	}
	if pendingOnly && !incoming {
		query = query.Where("f.requester_id = ?", userID)
	}
	if err := query.Scan(&scanned).Error; err != nil {
		return nil, err
	}
	rows := make([]FriendRow, 0, len(scanned))
	for _, item := range scanned {
		parsed, err := enum.FriendStatusString(item.Status)
		if err != nil {
			return nil, err
		}
		rows = append(rows, FriendRow{
			UserID:      item.UserID,
			Username:    item.Username,
			DisplayName: item.DisplayName,
			Status:      parsed,
			RequesterID: item.RequesterID,
		})
	}
	return rows, nil
}

// SearchCandidates ranks name matches and exact normalized phone matches before
// applying the candidate cap. Phone numbers are never searched by substring.
func (r *FriendshipRepository) SearchCandidates(ctx context.Context, viewer uuid.UUID, keyword, exactPhone string) ([]UserCandidate, error) {
	var scanned []userScan
	const phone = `CASE WHEN regexp_replace(number_phone,'[^0-9]','','g') ~ '^84[0-9]{9}$' THEN '0' || substring(regexp_replace(number_phone,'[^0-9]','','g') from 3) ELSE regexp_replace(number_phone,'[^0-9]','','g') END`
	query := r.db.WithContext(ctx).Table("users").Where("id <> ?", viewer).
		Select("id AS user_id, username, display_name, (? <> '' AND "+phone+" = ?) AS phone_matched", exactPhone, exactPhone).
		Where(`road2d_search_text(username) LIKE road2d_search_pattern(?) ESCAPE '\' OR road2d_search_text(display_name) LIKE road2d_search_pattern(?) ESCAPE '\' OR (? <> '' AND `+phone+` = ?)`, keyword, keyword, exactPhone, exactPhone).
		Order(clause.OrderBy{Expression: clause.Expr{SQL: `CASE WHEN ? <> '' AND ` + phone + ` = ? THEN 0 WHEN road2d_search_text(username) = ? OR road2d_search_text(display_name) = ? THEN 1 WHEN left(road2d_search_text(username),char_length(?)) = ? OR left(road2d_search_text(display_name),char_length(?)) = ? THEN 2 ELSE 3 END`, Vars: []any{exactPhone, exactPhone, keyword, keyword, keyword, keyword, keyword, keyword}}}).Order("lower(username), id")
	if err := query.Limit(searchCandidateCap).Scan(&scanned).Error; err != nil {
		return nil, err
	}
	out := make([]UserCandidate, 0, len(scanned))
	for _, item := range scanned {
		out = append(out, UserCandidate{
			UserID:       item.UserID,
			Username:     item.Username,
			DisplayName:  item.DisplayName,
			PhoneMatched: item.PhoneMatched,
		})
	}
	return out, nil
}

func (r *FriendshipRepository) Relations(ctx context.Context, viewer uuid.UUID, others []uuid.UUID) (map[uuid.UUID]model.Friendship, error) {
	out := map[uuid.UUID]model.Friendship{}
	if len(others) == 0 {
		return out, nil
	}
	var rows []model.Friendship
	err := r.db.WithContext(ctx).
		Where("(user_low_id = ? AND user_high_id IN ?) OR (user_high_id = ? AND user_low_id IN ?)",
			viewer, others, viewer, others).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.OtherUser(viewer)] = row
	}
	return out, nil
}

// MissingFriends returns ids in otherIDs that are not accepted friends of userID.
func (r *FriendshipRepository) MissingFriends(ctx context.Context, userID uuid.UUID, otherIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(otherIDs) == 0 {
		return nil, nil
	}
	var rows []model.Friendship
	err := r.db.WithContext(ctx).
		Where("status = ?", enum.FriendStatusAccepted.String()).
		Where("(user_low_id = ? AND user_high_id IN ?) OR (user_high_id = ? AND user_low_id IN ?)",
			userID, otherIDs, userID, otherIDs).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	found := map[uuid.UUID]struct{}{}
	for _, row := range rows {
		found[row.OtherUser(userID)] = struct{}{}
	}
	missing := make([]uuid.UUID, 0)
	for _, id := range otherIDs {
		if _, ok := found[id]; !ok {
			missing = append(missing, id)
		}
	}
	return missing, nil
}

type friendScan struct {
	UserID      uuid.UUID `gorm:"column:user_id"`
	Username    string    `gorm:"column:username"`
	DisplayName string    `gorm:"column:display_name"`
	Status      string    `gorm:"column:status"`
	RequesterID uuid.UUID `gorm:"column:requester_id"`
}

type userScan struct {
	UserID       uuid.UUID `gorm:"column:user_id"`
	Username     string    `gorm:"column:username"`
	DisplayName  string    `gorm:"column:display_name"`
	PhoneMatched bool      `gorm:"column:phone_matched"`
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
