package model

import (
	"time"

	authModel "Road-To-Destination-BE/module/authentication/model"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

const (
	StatusActive   = "active"
	StatusExpired  = "expired"
	StatusResolved = "resolved"
	StatusReplaced = "replaced"
)

// SOS keeps one historical signal. Version increases across all signals of a
// (trip, user), so a delayed event cannot restore a replaced or resolved signal.
type SOS struct {
	utils.Base
	TripID          uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:idx_sos_operation;uniqueIndex:idx_sos_version;uniqueIndex:idx_sos_open,where:closed_at IS NULL;index:idx_sos_history,priority:1"`
	Trip            *tripModel.Trip `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	UserID          uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:idx_sos_operation;uniqueIndex:idx_sos_version;uniqueIndex:idx_sos_open,where:closed_at IS NULL"`
	User            *authModel.User `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	ClientMessageID uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:idx_sos_operation"`
	SOSType         enum.SOSType    `gorm:"type:varchar(16);not null"`
	InitialDuration int             `gorm:"not null"`
	Version         int64           `gorm:"not null;uniqueIndex:idx_sos_version;check:chk_sos_version,version > 0"`
	StartAt         time.Time       `gorm:"not null;index:idx_sos_history,priority:2,sort:desc"`
	EndAt           time.Time       `gorm:"not null;check:chk_sos_times,end_at > start_at"`
	ClosedAt        *time.Time
	CloseReason     string `gorm:"type:varchar(16);not null;default:''"`
}

func (SOS) TableName() string { return "tracking_sos" }

func (s SOS) Status(now time.Time) string {
	if s.ClosedAt != nil {
		return s.CloseReason
	}
	if !now.Before(s.EndAt) {
		return StatusExpired
	}
	return StatusActive
}
