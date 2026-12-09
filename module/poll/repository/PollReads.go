package repository

import (
	"Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/module/poll/model/request"
	"Road-To-Destination-BE/module/poll/model/response"
	"Road-To-Destination-BE/module/poll/service"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (r *PollRepository) FindConversationID(ctx context.Context, actor, id uuid.UUID) (uuid.UUID, error) {
	if r.db == nil {
		return uuid.Nil, service.ErrUnavailable
	}
	var row struct{ ConversationID uuid.UUID }
	result := r.db.WithContext(ctx).Table("polls p").Select("p.conversation_id").Joins("JOIN trip_members tm ON tm.trip_id = p.trip_id").Where("p.id = ? AND tm.user_id = ? AND tm.status = 'active'", id, actor).Scan(&row)
	if result.Error != nil {
		return uuid.Nil, result.Error
	}
	if result.RowsAffected != 1 {
		return uuid.Nil, service.ErrNotFound
	}
	return row.ConversationID, nil
}
func (r *PollRepository) GetPoll(ctx context.Context, actor, id uuid.UUID) (response.PollResponse, error) {
	var result response.PollResponse
	err := r.transact(ctx, true, func(tx *gorm.DB) error {
		bound := NewPollRepository(tx, r.newContext)
		conversation, err := bound.FindConversationID(ctx, actor, id)
		if err != nil {
			return err
		}
		scope, err := r.newContext(tx).ReadConversation(ctx, actor, conversation)
		if err != nil {
			return err
		}
		var row model.Poll
		if err := tx.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
			return mapNotFound(err)
		}
		views, err := bound.readViews(ctx, actor, scope, []model.Poll{row})
		if err == nil {
			result = views[0]
		}
		return err
	})
	return result, err
}
func (r *PollRepository) ListPolls(ctx context.Context, actor, conversation uuid.UUID, in request.ListPollsRequest) (response.PollListResponse, error) {
	result := response.PollListResponse{Items: []response.PollResponse{}}
	err := r.transact(ctx, true, func(tx *gorm.DB) error {
		scope, err := r.newContext(tx).ReadConversation(ctx, actor, conversation)
		if err != nil {
			return err
		}
		query := tx.WithContext(ctx).Where("conversation_id = ?", conversation)
		if in.Status != "" {
			query = query.Where("status = ?", in.Status)
		}
		if in.BeforeID != nil {
			var boundary model.Poll
			if err := tx.WithContext(ctx).Where("id = ? AND conversation_id = ?", *in.BeforeID, conversation).First(&boundary).Error; err != nil {
				return mapNotFound(err)
			}
			query = query.Where("(created_at,id) < (?,?)", boundary.CreatedAt, boundary.ID)
		}
		var rows []model.Poll
		if err := query.Order("created_at DESC, id DESC").Limit(in.Limit + 1).Find(&rows).Error; err != nil {
			return err
		}
		result.HasMore = len(rows) > in.Limit
		if result.HasMore {
			rows = rows[:in.Limit]
			id := rows[len(rows)-1].ID
			result.NextBeforeID = &id
		}
		result.Items, err = NewPollRepository(tx, r.newContext).readViews(ctx, actor, scope, rows)
		return err
	})
	return result, err
}

// readViews batches options, eligible counts and the caller's vote in one snapshot.
func (r *PollRepository) readViews(ctx context.Context, actor uuid.UUID, scope service.ConversationScope, rows []model.Poll) ([]response.PollResponse, error) {
	result := make([]response.PollResponse, 0, len(rows))
	if len(rows) == 0 {
		return result, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	var options []model.PollOption
	if err := r.db.WithContext(ctx).Where("poll_id IN ?", ids).Order("poll_id, position").Find(&options).Error; err != nil {
		return nil, err
	}
	var counts []struct {
		PollID, OptionID uuid.UUID
		Count            int64
	}
	if err := r.db.WithContext(ctx).Table("poll_votes v").Select("v.poll_id, v.option_id, count(*) AS count").
		Joins("JOIN trip_members tm ON tm.user_id = v.user_id AND tm.trip_id = ? AND tm.status = 'active'", scope.TripID).
		Where("v.poll_id IN ?", ids).Group("v.poll_id, v.option_id").Scan(&counts).Error; err != nil {
		return nil, err
	}
	countMap := map[uuid.UUID]int64{}
	for _, row := range counts {
		countMap[row.OptionID] = row.Count
	}
	var own []model.PollVote
	if err := r.db.WithContext(ctx).Where("poll_id IN ? AND user_id = ?", ids, actor).Find(&own).Error; err != nil {
		return nil, err
	}
	ownMap := map[uuid.UUID]uuid.UUID{}
	for _, row := range own {
		ownMap[row.PollID] = row.OptionID
	}
	var eligible int64
	if err := r.db.WithContext(ctx).Table("trip_members").Where("trip_id = ? AND status = 'active'", scope.TripID).Count(&eligible).Error; err != nil {
		return nil, err
	}
	optionMap := map[uuid.UUID][]model.PollOption{}
	for _, row := range options {
		optionMap[row.PollID] = append(optionMap[row.PollID], row)
	}
	for _, row := range rows {
		view := response.PollResponse{ID: row.ID, ConversationID: row.ConversationID, MessageID: row.MessageID, CreatorID: row.CreatorID, Question: row.Question, Status: row.Status, EndsAt: row.EndsAt, ClosedAt: row.ClosedAt, CloseReason: row.CloseReason, CancellationReason: row.CancellationReason, Revision: row.Revision, CreatedTime: row.CreatedAt, Options: []response.OptionResponse{}, EligibleVoterCount: eligible}
		view.IsExpired = !scope.Now.Before(row.EndsAt)
		view.CanVote = row.Status == enum.PollStatusOpen && !view.IsExpired
		view.CanManage = scope.CanManage || (row.CreatorID != nil && *row.CreatorID == actor)
		if vote, ok := ownMap[row.ID]; ok {
			view.ViewerOptionID = &vote
		}
		frozen := map[uuid.UUID]int64{}
		if row.Status == enum.PollStatusClosed {
			var snapshot model.Result
			if err := json.Unmarshal(row.ResultSnapshot, &snapshot); err != nil {
				return nil, err
			}
			view.Result = &snapshot
			view.EligibleVoterCount = snapshot.EligibleVoterCount
			for _, option := range snapshot.Options {
				frozen[option.OptionID] = option.VoteCount
			}
		}
		for _, option := range optionMap[row.ID] {
			count := countMap[option.ID]
			if row.Status == enum.PollStatusClosed {
				count = frozen[option.ID]
			}
			view.Options = append(view.Options, response.OptionResponse{ID: option.ID, Kind: option.Kind, Label: option.Label, Position: option.Position, VoteCount: count})
			view.TotalVotes += count
		}
		result = append(result, view)
	}
	return result, nil
}

// ReadPollCards is a public read capability; Conversation defines its own card DTO.
func (r *PollRepository) ReadPollCards(ctx context.Context, actor, conversation uuid.UUID, messages []uuid.UUID) (map[uuid.UUID]response.PollResponse, error) {
	result := map[uuid.UUID]response.PollResponse{}
	if len(messages) == 0 {
		return result, nil
	}
	err := r.transact(ctx, true, func(tx *gorm.DB) error {
		scope, err := r.newContext(tx).ReadConversation(ctx, actor, conversation)
		if err != nil {
			return err
		}
		var rows []model.Poll
		if err := tx.WithContext(ctx).Where("conversation_id = ? AND message_id IN ?", conversation, messages).Find(&rows).Error; err != nil {
			return err
		}
		views, err := NewPollRepository(tx, r.newContext).readViews(ctx, actor, scope, rows)
		if err != nil {
			return err
		}
		for _, view := range views {
			result[view.MessageID] = view
		}
		return nil
	})
	return result, err
}
