package model

import (
	assetModel "Road-To-Destination-BE/module/asset/model"
	"github.com/google/uuid"
)

type CommentAsset struct {
	CommentID uuid.UUID             `gorm:"type:uuid;primaryKey;uniqueIndex:idx_comment_asset_position,priority:1"`
	AssetID   uuid.UUID             `gorm:"type:uuid;primaryKey;uniqueIndex:idx_comment_asset_owner"`
	Position  int                   `gorm:"not null;check:chk_comment_asset_position,position >= 0 AND position < 6;uniqueIndex:idx_comment_asset_position,priority:2"`
	Comment   PostComment           `gorm:"foreignKey:CommentID;constraint:OnDelete:RESTRICT" json:"-"`
	Asset     assetModel.MediaAsset `gorm:"foreignKey:AssetID;constraint:OnDelete:RESTRICT" json:"-"`
}

func (CommentAsset) TableName() string { return "comment_assets" }
