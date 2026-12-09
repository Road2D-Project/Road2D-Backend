package repository

import (
	"Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/module/poll/service"
	"context"
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type ContextFactory func(*gorm.DB) service.ConversationContext
type PollRepository struct {
	db         *gorm.DB
	newContext ContextFactory
}

func NewPollRepository(db *gorm.DB, factory ContextFactory) *PollRepository {
	return &PollRepository{db, factory}
}
func (r *PollRepository) Transaction(ctx context.Context, actor, conversation uuid.UUID, system bool, run func(service.PollWrite) error) error {
	if r.db == nil {
		return service.ErrUnavailable
	}
	return r.transact(ctx, false, func(tx *gorm.DB) error {
		chat := r.newContext(tx)
		scope, err := chat.LockConversation(ctx, actor, conversation, system)
		if err != nil {
			return err
		}
		records := NewPollRepository(tx, r.newContext)
		return run(service.PollWrite{Scope: scope, Polls: records, Options: records, Votes: records, Chat: chat, DatabaseTime: records.DatabaseTime})
	})
}
func (r *PollRepository) transact(ctx context.Context, readOnly bool, run func(*gorm.DB) error) error {
	if r.db == nil {
		return service.ErrUnavailable
	}
	for attempt := 0; attempt < 3; attempt++ {
		options := &sql.TxOptions{}
		if readOnly {
			options.Isolation = sql.LevelRepeatableRead
			options.ReadOnly = true
		}
		err := r.db.WithContext(ctx).Transaction(run, options)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || (pg.Code != "40001" && pg.Code != "40P01") {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return service.ErrUnavailable
}
func (r *PollRepository) DatabaseTime(ctx context.Context) (time.Time, error) {
	var now time.Time
	err := r.db.WithContext(ctx).Raw("SELECT clock_timestamp()").Scan(&now).Error
	return now, err
}
func mapNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return service.ErrNotFound
	}
	return err
}
func (r *PollRepository) FindPollByMessage(ctx context.Context, id uuid.UUID) (*model.Poll, error) {
	var row model.Poll
	err := r.db.WithContext(ctx).First(&row, "message_id = ?", id).Error
	return &row, mapNotFound(err)
}
func (r *PollRepository) LockPoll(ctx context.Context, id uuid.UUID) (*model.Poll, error) {
	var row model.Poll
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error
	return &row, mapNotFound(err)
}
func (r *PollRepository) InsertPoll(ctx context.Context, row *model.Poll) error {
	return r.db.WithContext(ctx).Omit("Message", "Conversation", "Trip", "Creator").Create(row).Error
}
func (r *PollRepository) SavePoll(ctx context.Context, row *model.Poll) error {
	return r.db.WithContext(ctx).Model(&model.Poll{}).Where("id = ?", row.ID).Updates(map[string]any{"status": row.Status, "revision": row.Revision, "closed_at": row.ClosedAt, "close_reason": row.CloseReason, "cancellation_reason": row.CancellationReason, "result_snapshot": row.ResultSnapshot}).Error
}
func (r *PollRepository) InsertOptions(ctx context.Context, rows []model.PollOption) error {
	return r.db.WithContext(ctx).Omit("Poll").Create(&rows).Error
}
func (r *PollRepository) ReadOptions(ctx context.Context, id uuid.UUID) ([]model.PollOption, error) {
	var rows []model.PollOption
	err := r.db.WithContext(ctx).Where("poll_id = ?", id).Order("position").Find(&rows).Error
	return rows, err
}
func (r *PollRepository) ReadVote(ctx context.Context, poll, actor uuid.UUID) (*uuid.UUID, error) {
	var row model.PollVote
	err := r.db.WithContext(ctx).Where("poll_id = ? AND user_id = ?", poll, actor).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row.OptionID, nil
}
func (r *PollRepository) SetVote(ctx context.Context, poll, actor, option uuid.UUID, now time.Time) error {
	row := model.PollVote{PollID: poll, UserID: actor, OptionID: option, CreatedAt: now, UpdatedAt: now}
	return r.db.WithContext(ctx).Omit("Poll", "User").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "poll_id"}, {Name: "user_id"}}, DoUpdates: clause.Assignments(map[string]any{"option_id": option, "updated_at": now})}).Create(&row).Error
}
func (r *PollRepository) RemoveVote(ctx context.Context, poll, actor uuid.UUID) error {
	return r.db.WithContext(ctx).Where("poll_id = ? AND user_id = ?", poll, actor).Delete(&model.PollVote{}).Error
}
func (r *PollRepository) ReadTally(ctx context.Context, poll, trip uuid.UUID) (service.Tally, error) {
	tally := service.Tally{Counts: map[uuid.UUID]int64{}}
	var rows []struct {
		OptionID uuid.UUID
		Count    int64
	}
	if err := r.db.WithContext(ctx).Table("poll_votes v").Select("v.option_id, count(*) AS count").
		Joins("JOIN trip_members tm ON tm.user_id = v.user_id AND tm.trip_id = ? AND tm.status = 'active'", trip).Where("v.poll_id = ?", poll).Group("v.option_id").Scan(&rows).Error; err != nil {
		return tally, err
	}
	for _, row := range rows {
		tally.Counts[row.OptionID] = row.Count
		tally.TotalVotes += row.Count
	}
	err := r.db.WithContext(ctx).Table("trip_members").Where("trip_id = ? AND status = 'active'", trip).Count(&tally.EligibleVoters).Error
	return tally, err
}
