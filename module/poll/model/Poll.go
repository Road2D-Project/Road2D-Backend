package model

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	conversationModel "Road-To-Destination-BE/module/conversation/model"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"encoding/json"
	"github.com/google/uuid"
	"time"
)

type Poll struct {
	utils.Base
	MessageID          uuid.UUID                       `gorm:"type:uuid;not null;uniqueIndex"`
	Message            *conversationModel.Message      `gorm:"foreignKey:MessageID;constraint:OnDelete:CASCADE" json:"-"`
	ConversationID     uuid.UUID                       `gorm:"type:uuid;not null"`
	Conversation       *conversationModel.Conversation `gorm:"foreignKey:ConversationID;constraint:OnDelete:CASCADE" json:"-"`
	TripID             uuid.UUID                       `gorm:"type:uuid;not null;index"`
	Trip               *tripModel.Trip                 `gorm:"foreignKey:TripID;constraint:OnDelete:CASCADE" json:"-"`
	CreatorID          *uuid.UUID                      `gorm:"type:uuid"`
	Creator            *authModel.User                 `gorm:"foreignKey:CreatorID;constraint:OnDelete:SET NULL" json:"-"`
	Question           string                          `gorm:"type:text;not null;check:chk_poll_question,char_length(question) BETWEEN 1 AND 500 AND question ~ '[^[:space:]]'"`
	Status             enum.PollStatus                 `gorm:"type:varchar(16);not null;check:chk_poll_status,status IN ('open','closed','cancelled')"`
	EndsAt             time.Time                       `gorm:"not null"`
	ClosedAt           *time.Time
	CloseReason        string          `gorm:"type:varchar(16);not null;default:''"`
	CancellationReason string          `gorm:"type:text;not null;default:''"`
	Revision           int64           `gorm:"not null;default:1;check:chk_poll_revision,revision > 0"`
	ResultSnapshot     json.RawMessage `gorm:"type:jsonb"`
}

func (Poll) TableName() string { return "polls" }
