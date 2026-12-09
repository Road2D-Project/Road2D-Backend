package persistence

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/social/internal/common"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func Profiles(db *gorm.DB, ids []uuid.UUID) (map[uuid.UUID]common.UserProfile, error) {
	result := map[uuid.UUID]common.UserProfile{}
	if len(ids) == 0 {
		return result, nil
	}
	var rows []common.UserProfile
	if err := db.Model(&authModel.User{}).Select("id, username").Where("id IN ?", ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ID] = row
	}
	return result, nil
}
