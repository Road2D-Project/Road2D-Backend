package model

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	"github.com/google/uuid"
	"time"
)

type PollVote struct {
	PollID uuid.UUID       `gorm:"type:uuid;primaryKey;index:idx_poll_vote_option,priority:1"`
	Poll   *Poll           `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	UserID uuid.UUID       `gorm:"type:uuid;primaryKey"`
	User   *authModel.User `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	// Composite (poll_id, option_id) FK is installed by V16, not an ID-only FK.
	OptionID  uuid.UUID `gorm:"type:uuid;not null;index:idx_poll_vote_option,priority:2"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (PollVote) TableName() string { return "poll_votes" }
