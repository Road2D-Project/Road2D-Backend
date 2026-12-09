package model

import (
	"Road-To-Destination-BE/utils"
	"github.com/google/uuid"
	"time"
)

// Each attempt has its own final key. A stale worker can never overwrite an
// adopted final object. No cascade FK may remove its cleanup identity.
type ProcessingAttempt struct {
	utils.Base
	AssetID      uuid.UUID `gorm:"type:uuid;not null;index"`
	ObjectPath   string    `gorm:"type:text;not null;uniqueIndex"`
	Keep         bool      `gorm:"not null;default:false"`
	CleanupAfter time.Time `gorm:"not null;index"`
	CleanedAt    *time.Time
}

func (ProcessingAttempt) TableName() string { return "asset_processing_attempts" }
