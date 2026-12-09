// Package access exposes Conversation-owned capabilities to other modules.
package access

import (
	"Road-To-Destination-BE/module/conversation/model"
	"Road-To-Destination-BE/module/conversation/repository"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"time"
)

type PollScope struct {
	ConversationID, TripID uuid.UUID
	CanManage              bool
	Now                    time.Time
}
type PollMessage struct {
	ID              uuid.UUID
	Seq             int64
	RequestHash     string
	IsPoll, Deleted bool
}
type PollContext struct {
	db    *gorm.DB
	write *repository.MutationRepository
}

func NewPollContext(tx *gorm.DB) *PollContext { return &PollContext{db: tx} }
func (a *PollContext) LockConversation(ctx context.Context, actor, id uuid.UUID, system bool) (PollScope, error) {
	var err error
	records := repository.NewMutationRepository(a.db)
	if system {
		a.write, err = records.LockSystemContext(ctx, id)
	} else {
		a.write, err = records.LockContext(ctx, actor, id)
	}
	if err != nil {
		return PollScope{}, err
	}
	return PollScope{ConversationID: id, TripID: a.write.Conversation.TripID, CanManage: a.write.Member != nil && a.write.Member.Role.CanManageMembers(), Now: a.write.Now}, nil
}
func (a *PollContext) ReadConversation(ctx context.Context, actor, id uuid.UUID) (PollScope, error) {
	var row struct {
		TripID uuid.UUID
		Role   enum.TripRole
	}
	result := a.db.WithContext(ctx).Table("conversations c").Select("c.trip_id, tm.role").
		Joins("JOIN trip_members tm ON tm.trip_id = c.trip_id").Where("c.id = ? AND tm.user_id = ? AND tm.status = 'active'", id, actor).Scan(&row)
	if result.Error != nil {
		return PollScope{}, result.Error
	}
	if result.RowsAffected != 1 {
		return PollScope{}, repository.ErrConversationNotFound
	}
	var now time.Time
	if err := a.db.WithContext(ctx).Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
		return PollScope{}, err
	}
	return PollScope{ConversationID: id, TripID: row.TripID, CanManage: row.Role.CanManageMembers(), Now: now}, nil
}
func (a *PollContext) FindAttempt(ctx context.Context, operation uuid.UUID) (*PollMessage, error) {
	row, err := a.write.FindClientMessage(ctx, operation)
	if err != nil || row == nil {
		return nil, err
	}
	return &PollMessage{ID: row.ID, Seq: row.Seq, RequestHash: row.RequestHash, IsPoll: row.Kind == enum.MessageKindPoll, Deleted: row.DeletedAt != nil}, nil
}
func (a *PollContext) PublishMessage(ctx context.Context, actor, operation uuid.UUID, hash string) (PollMessage, error) {
	row := model.Message{ConversationID: a.write.Conversation.ID, SenderID: &actor, Seq: a.write.Conversation.NextMessageSeq, Kind: enum.MessageKindPoll, ClientMessageID: &operation, RequestHash: hash, Revision: 1}
	row.CreatedAt, row.UpdatedAt = a.write.Now, a.write.Now
	if err := a.write.InsertMessage(ctx, &row); err != nil {
		return PollMessage{}, err
	}
	a.write.Conversation.NextMessageSeq++
	return PollMessage{ID: row.ID, Seq: row.Seq, RequestHash: hash, IsPoll: true}, nil
}
func (a *PollContext) AppendPollEvent(ctx context.Context, kind string, poll, message uuid.UUID, seq, revision int64) error {
	payload := model.ConversationEventPayload{PollID: &poll, MessageID: &message, Revision: &revision}
	if seq > 0 {
		payload.MessageSeq = &seq
	}
	target := poll
	if kind == model.EventMessageCreated {
		target = message
	}
	return a.write.AppendEvent(ctx, kind, target, nil, payload)
}
