package repository

import (
	"Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/module/poll/service"
	"Road-To-Destination-BE/module/poll/worker"
	"context"
)

func (r *PollRepository) ListDuePolls(ctx context.Context, limit int) ([]worker.DuePoll, error) {
	if r.db == nil {
		return nil, service.ErrUnavailable
	}
	var result []worker.DuePoll
	// Stable candidate time permits the partial deadline index. The closing
	// transaction rechecks clock_timestamp() after taking the parent/poll locks.
	err := r.db.WithContext(ctx).Model(&model.Poll{}).Select("id, conversation_id").Where("status = 'open' AND ends_at <= CURRENT_TIMESTAMP").Order("ends_at, id").Limit(limit).Scan(&result).Error
	return result, err
}
