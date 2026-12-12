package model

import (
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"time"

	"github.com/google/uuid"
)

type MediaAsset struct {
	utils.Base
	// No cascade FK: cleanup must survive Trip/Conversation deletion.
	ReservedConversationID *uuid.UUID `json:"-" gorm:"type:uuid;index"`
	UploaderId             *uuid.UUID
	ReferenceId            *uuid.UUID
	OrderInStorage         *int
	// Legacy upload URL column retained for compatibility; new writes leave it empty.
	Url         string `json:"-"`
	ObjectPath  string `json:"-" gorm:"type:text"`
	ContentType string
	AssetName   string
	SizeBytes   int64
	Status      enum.AssetStatus `gorm:"column:status"`
	// Set only by a transaction-bound content integration; never from upload input.
	ClaimedAt        *time.Time `json:"-"`
	UploadExpiresAt  *time.Time `json:"-"`
	CleanupAfter     *time.Time `json:"-" gorm:"index"`
	StagingPath      string     `json:"-" gorm:"type:text;not null;default:''"`
	StagingCleanedAt *time.Time `json:"-"`
	ProcessingToken  *uuid.UUID `json:"-" gorm:"type:uuid"`
	ProcessingUntil  *time.Time `json:"-"`
	NextProcessingAt *time.Time `json:"-" gorm:"index"`
	InspectedAt      *time.Time `json:"-"`
	RejectionReason  string     `json:"-" gorm:"type:varchar(80);not null;default:''"`
}

func (MediaAsset) TableName() string { return "media_asset" }
