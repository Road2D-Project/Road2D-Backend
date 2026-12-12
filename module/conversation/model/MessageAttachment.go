package model

import (
	assetModel "Road-To-Destination-BE/module/asset/model"
	"github.com/google/uuid"
)

type MessageAttachment struct {
	MessageID uuid.UUID              `gorm:"type:uuid;primaryKey;uniqueIndex:idx_message_attachment_position,priority:1"`
	AssetID   uuid.UUID              `gorm:"type:uuid;primaryKey;uniqueIndex:idx_message_attachment_owner"`
	Position  int                    `gorm:"not null;check:chk_message_attachment_position,position >= 0 AND position < 6;uniqueIndex:idx_message_attachment_position,priority:2"`
	Message   *Message               `gorm:"foreignKey:MessageID;constraint:OnDelete:CASCADE" json:"-"`
	Asset     *assetModel.MediaAsset `gorm:"foreignKey:AssetID;constraint:OnDelete:RESTRICT" json:"-"`
}

func (MessageAttachment) TableName() string { return "message_attachments" }
