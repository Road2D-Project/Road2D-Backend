package repository

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type AssetRepository struct{ db *gorm.DB }

func NewAssetRepository(db *gorm.DB) *AssetRepository { return &AssetRepository{db: db} }
func (a *AssetRepository) CreatePendingAsset(ctx context.Context, asset *model.MediaAsset) (*uuid.UUID, error) {
	if err := a.db.WithContext(ctx).Create(asset).Error; err != nil {
		return nil, err
	}
	return &asset.ID, nil
}

func (a *AssetRepository) BeginOwnedAssetDeletion(ctx context.Context, actor, id uuid.UUID) (*model.MediaAsset, error) {
	var row model.MediaAsset
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND uploader_id = ?", id, actor).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return service.ErrAssetNotFound
		}
		if err != nil {
			return err
		}
		if row.Status == enum.DELETED {
			return nil
		}
		if row.ReferenceId != nil || row.ClaimedAt != nil {
			return service.ErrAssetConflict
		}
		if row.ObjectPath == "" {
			return service.ErrLegacyAsset
		}
		if row.Status != enum.PENDING && row.Status != enum.CONFIRMED && row.Status != enum.DELETING {
			return service.ErrAssetConflict
		}
		if row.Status == enum.DELETING {
			return nil
		}
		if err := tx.Model(&row).Updates(map[string]any{"status": enum.DELETING, "cleanup_after": time.Now().UTC()}).Error; err != nil {
			return err
		}
		row.Status = enum.DELETING
		return nil
	})
	return &row, err
}

func (a *AssetRepository) FindAsset(ctx context.Context, id uuid.UUID) (*model.MediaAsset, error) {
	var row model.MediaAsset
	err := a.db.WithContext(ctx).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, service.ErrAssetNotFound
	}
	return &row, err
}

func (a *AssetRepository) CompleteOwnedAssetDeletion(ctx context.Context, actor, id uuid.UUID) error {
	result := a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id = ? AND uploader_id = ? AND status IN ?", id, actor, []enum.AssetStatus{enum.DELETING, enum.DELETED}).Update("status", enum.DELETED)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if _, err := a.FindOwnedAsset(ctx, actor, id); err != nil {
			return err
		}
		return service.ErrAssetConflict
	}
	return nil
}
func (a *AssetRepository) FindOwnedAsset(ctx context.Context, actor, id uuid.UUID) (*model.MediaAsset, error) {
	var asset model.MediaAsset
	err := a.db.WithContext(ctx).Where("id = ? AND uploader_id = ?", id, actor).First(&asset).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, service.ErrAssetNotFound
	}
	return &asset, err
}
func (a *AssetRepository) ConfirmOwnedAsset(ctx context.Context, actor, id uuid.UUID) error {
	result := a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id = ? AND uploader_id = ? AND status IN ?", id, actor, []enum.AssetStatus{enum.PENDING, enum.CONFIRMED}).Update("status", enum.CONFIRMED)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if _, err := a.FindOwnedAsset(ctx, actor, id); err != nil {
			return err
		}
		return service.ErrAssetConflict
	}
	return nil
}
