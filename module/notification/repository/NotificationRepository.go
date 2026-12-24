package repository

import (
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/model/response"
	"context"
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type Boundary struct {
	CreatedAt time.Time `json:"createdAt"`
	ID        uuid.UUID `json:"id"`
}

type NotificationRepository struct{ db *gorm.DB }

func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

func inbox(db *gorm.DB, recipient uuid.UUID) *gorm.DB {
	return db.Model(&model.Notification{}).Where("recipient_id = ?", recipient)
}

func withActor(db *gorm.DB) *gorm.DB {
	return db.Preload("Actor", func(tx *gorm.DB) *gorm.DB { return tx.Select("id", "username", "display_name") })
}

func (r *NotificationRepository) List(ctx context.Context, user uuid.UUID, before *Boundary, unread bool, limit int) ([]model.Notification, int64, error) {
	rows, counts, err := r.ListFiltered(ctx, user, before, unread, limit, "", "")
	return rows, counts.Community + counts.Explore + counts.Invitations, err
}

func unreadCounts(db *gorm.DB, user uuid.UUID) (response.UnreadCounts, error) {
	var counts []struct {
		Type  string
		Count int64
	}
	var result response.UnreadCounts
	if err := inbox(db, user).Select("type, count(*) AS count").Where("read_at IS NULL").Group("type").Scan(&counts).Error; err != nil {
		return result, err
	}
	for _, row := range counts {
		switch model.Category(row.Type) {
		case "community":
			result.Community += row.Count
		case "invitations":
			result.Invitations += row.Count
		default:
			result.Explore += row.Count
		}
	}
	return result, nil
}

func (r *NotificationRepository) ListFiltered(ctx context.Context, user uuid.UUID, before *Boundary, unread bool, limit int, category, kind string) ([]model.Notification, response.UnreadCounts, error) {
	rows := make([]model.Notification, 0)
	var counts response.UnreadCounts
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		counts, err = unreadCounts(tx, user)
		if err != nil {
			return err
		}
		query := inbox(tx, user)
		if category == "explore" {
			query = query.Where("type NOT IN ?", append(model.TypesInCategory("community"), model.TypesInCategory("invitations")...))
		} else if category != "" {
			query = query.Where("type IN ?", model.TypesInCategory(category))
		}
		if kind != "" {
			query = query.Where("type = ?", kind)
		}
		if unread {
			query = query.Where("read_at IS NULL")
		}
		if before != nil {
			query = query.Where("(created_at, id) < (?, ?)", before.CreatedAt, before.ID)
		}
		return withActor(query).Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return rows, counts, err
}

func (r *NotificationRepository) UnreadCounts(ctx context.Context, user uuid.UUID) (response.UnreadCounts, error) {
	return unreadCounts(r.db.WithContext(ctx), user)
}

func (r *NotificationRepository) Get(ctx context.Context, user, id uuid.UUID) (*model.Notification, error) {
	var row model.Notification
	err := withActor(inbox(r.db.WithContext(ctx), user)).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &row, err
}

func (r *NotificationRepository) UnreadCount(ctx context.Context, user uuid.UUID) (int64, error) {
	var count int64
	err := inbox(r.db.WithContext(ctx), user).Where("read_at IS NULL").Count(&count).Error
	return count, err
}

func (r *NotificationRepository) MarkRead(ctx context.Context, user, id uuid.UUID) (model.ReadUpdate, error) {
	update := model.ReadUpdate{NotificationID: &id}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.Notification
		err := inbox(tx, user).Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if row.ReadAt != nil {
			update.ReadAt = *row.ReadAt
			return nil
		}
		// PostgreSQL persists microseconds; return the exact value future reads use.
		update.ReadAt = time.Now().UTC().Truncate(time.Microsecond)
		if err := inbox(tx, user).Where("id = ?", id).Update("read_at", update.ReadAt).Error; err != nil {
			return err
		}
		return appendEvent(tx, user, id, model.EventRead, update)
	})
	return update, err
}

func (r *NotificationRepository) MarkAllRead(ctx context.Context, user uuid.UUID) (model.ReadUpdate, error) {
	update := model.ReadUpdate{All: true, ReadAt: time.Now().UTC().Truncate(time.Microsecond)}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := inbox(tx, user).Where("read_at IS NULL AND created_at <= ?", update.ReadAt).Update("read_at", update.ReadAt)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		return appendEvent(tx, user, user, model.EventRead, update)
	})
	return update, err
}
