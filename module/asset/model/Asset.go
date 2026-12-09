package model

import (
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type MediaAsset struct {
	utils.Base
	UploaderId     *uuid.UUID
	ReferenceId    *uuid.UUID
	OrderInStorage *int
	// Legacy upload URL column retained for compatibility; new writes leave it empty.
	Url         string `json:"-"`
	ObjectPath  string `json:"-" gorm:"type:text"`
	ContentType string
	AssetName   string
	SizeBytes   int64
	Status      enum.AssetStatus `gorm:"column:status"`
}

func (MediaAsset) TableName() string { return "media_asset" }
