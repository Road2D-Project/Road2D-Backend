package model

import "Road-To-Destination-BE/utils"
import "github.com/google/uuid"

type PollOption struct {
	utils.Base
	PollID          uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_poll_option_position,priority:1;uniqueIndex:idx_poll_option_label,priority:1"`
	Poll            *Poll     `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Kind            string    `gorm:"type:varchar(16);not null;check:chk_poll_option_kind,kind = 'text'"`
	Label           string    `gorm:"type:text;not null;check:chk_poll_option_label,char_length(label) BETWEEN 1 AND 200 AND label ~ '[^[:space:]]'"`
	NormalizedLabel string    `gorm:"type:text;not null;uniqueIndex:idx_poll_option_label,priority:2"`
	Position        int       `gorm:"not null;check:chk_poll_option_position,position >= 0 AND position < 10;uniqueIndex:idx_poll_option_position,priority:2"`
}

func (PollOption) TableName() string { return "poll_options" }
