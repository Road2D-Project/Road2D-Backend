package model

import (
	assetModel "Road-To-Destination-BE/module/asset/model"
	"github.com/google/uuid"
)

// One asset belongs to one post. The asset's permanent claim prevents reuse after detach.
type PostAsset struct {
	PostID   uuid.UUID             `gorm:"type:uuid;primaryKey;uniqueIndex:idx_post_asset_position,priority:1"`
	AssetID  uuid.UUID             `gorm:"type:uuid;primaryKey;uniqueIndex:idx_post_asset_owner"`
	Position int                   `gorm:"not null;check:chk_post_asset_position,position >= 0 AND position < 6;uniqueIndex:idx_post_asset_position,priority:2"`
	Post     Post                  `gorm:"foreignKey:PostID;constraint:OnDelete:RESTRICT" json:"-"`
	Asset    assetModel.MediaAsset `gorm:"foreignKey:AssetID;constraint:OnDelete:RESTRICT" json:"-"`
}

func (PostAsset) TableName() string { return "post_assets" }
