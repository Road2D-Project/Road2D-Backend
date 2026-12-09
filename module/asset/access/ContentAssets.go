// Package access exposes transaction-bound operations for content attachments.
package access

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"sort"
	"time"
)

type AssetInfo struct {
	ID                                 uuid.UUID
	ObjectPath, AssetName, ContentType string
	SizeBytes                          int64
}

type ContentAssets struct{ db *gorm.DB }

func NewContentAssets(tx *gorm.DB) *ContentAssets { return &ContentAssets{db: tx} }

// ClaimAssets must run in the caller's transaction, after locking the parent.
// Deterministic lock order also protects against simultaneous claims by two posts.
func (a *ContentAssets) ClaimAssets(ctx context.Context, actor uuid.UUID, ids []uuid.UUID) error {
	return a.claimAssets(ctx, actor, nil, ids)
}
func (a *ContentAssets) ClaimMessageAssets(ctx context.Context, actor, conversation uuid.UUID, ids []uuid.UUID) error {
	if conversation == uuid.Nil {
		return service.ErrInvalidInput
	}
	return a.claimAssets(ctx, actor, &conversation, ids)
}
func (a *ContentAssets) claimAssets(ctx context.Context, actor uuid.UUID, conversation *uuid.UUID, ids []uuid.UUID) error {
	ordered := append([]uuid.UUID(nil), ids...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].String() < ordered[j].String() })
	for _, id := range ordered {
		var row model.MediaAsset
		err := a.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return service.ErrAssetNotFound
		}
		if err != nil {
			return err
		}
		if row.UploaderId == nil || *row.UploaderId != actor {
			return service.ErrAssetNotFound
		}
		if row.Status != enum.READY || row.ClaimedAt != nil || row.ReferenceId != nil || row.ObjectPath == "" {
			return service.ErrAssetConflict
		}
		if (conversation == nil && row.ReservedConversationID != nil) || (conversation != nil && (row.ReservedConversationID == nil || *conversation != *row.ReservedConversationID)) {
			return service.ErrAssetConflict
		}
		now := time.Now().UTC()
		if err := a.db.WithContext(ctx).Model(&row).Update("claimed_at", now).Error; err != nil {
			return err
		}
	}
	return nil
}

// RetireAssets persists deletion intent without making network calls. The marker
// survives parent deletion and process crashes and is consumed by the cleanup worker.
func (a *ContentAssets) RetireAssets(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return a.db.WithContext(ctx).Model(&model.MediaAsset{}).
		Where("id IN ? AND claimed_at IS NOT NULL AND status IN ?", ids, []enum.AssetStatus{enum.READY, enum.PROCESSING, enum.REJECTED, enum.CONFIRMED}).
		Updates(map[string]any{"status": enum.DELETING, "cleanup_after": time.Now().UTC()}).Error
}

func (a *ContentAssets) ReadAssets(ctx context.Context, ids []uuid.UUID) ([]AssetInfo, error) {
	result := []AssetInfo{}
	if len(ids) == 0 {
		return result, nil
	}
	var rows []model.MediaAsset
	if err := a.db.WithContext(ctx).Where("id IN ? AND status = ? AND claimed_at IS NOT NULL", ids, enum.READY).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result = append(result, AssetInfo{row.ID, row.ObjectPath, row.AssetName, row.ContentType, row.SizeBytes})
	}
	return result, nil
}
