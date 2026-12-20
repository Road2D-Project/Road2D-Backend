package persistence

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Providers are bound to the same transaction/snapshot as the relation repository.
type ContentAssetStore interface {
	ClaimMedia(context.Context, uuid.UUID, []uuid.UUID, []uuid.UUID) error
	RetireMedia(context.Context, []uuid.UUID) error
	ReadMedia(context.Context, []uuid.UUID) (map[uuid.UUID]common.MediaAssetView, error)
}
type AttachmentKind uint8

const (
	PostAttachments AttachmentKind = iota
	CommentAttachments
)

type ContentAttachments struct {
	db            *gorm.DB
	media         ContentAssetStore
	table, column string
}

// SQL identifiers are selected by server constants, never a request parameter.
func NewContentAttachments(db *gorm.DB, media ContentAssetStore, kind AttachmentKind) *ContentAttachments {
	table, column := "post_assets", "post_id"
	if kind == CommentAttachments {
		table, column = "comment_assets", "comment_id"
	}
	return &ContentAttachments{db, media, table, column}
}
func (a *ContentAttachments) CountAttachments(ctx context.Context, parent uuid.UUID) (int64, error) {
	var count int64
	err := a.db.WithContext(ctx).Table(a.table).Where(a.column+" = ?", parent).Count(&count).Error
	return count, err
}
func (a *ContentAttachments) ReplaceAttachments(ctx context.Context, actor, parent uuid.UUID, ids []uuid.UUID) error {
	var previous []uuid.UUID
	if err := a.db.WithContext(ctx).Table(a.table).Where(a.column+" = ?", parent).Pluck("asset_id", &previous).Error; err != nil {
		return err
	}
	existing, wanted := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, id := range previous {
		existing[id] = true
	}
	var added, removed []uuid.UUID
	for _, id := range ids {
		wanted[id] = true
		if !existing[id] {
			added = append(added, id)
		}
	}
	for _, id := range previous {
		if !wanted[id] {
			removed = append(removed, id)
		}
	}
	if err := a.media.ClaimMedia(ctx, actor, added, ids); err != nil {
		return err
	}
	if err := a.media.RetireMedia(ctx, removed); err != nil {
		return err
	}
	if err := a.db.WithContext(ctx).Exec("DELETE FROM "+a.table+" WHERE "+a.column+" = ?", parent).Error; err != nil {
		return err
	}
	for position, id := range ids {
		if err := a.db.WithContext(ctx).Table(a.table).Create(map[string]any{a.column: parent, "asset_id": id, "position": position}).Error; err != nil {
			return err
		}
	}
	return nil
}

// Parent IDs must already be filtered through the owning content's read policy.
func (a *ContentAttachments) ListAttachments(ctx context.Context, parents []uuid.UUID) (map[uuid.UUID][]common.MediaAssetView, error) {
	result := map[uuid.UUID][]common.MediaAssetView{}
	if len(parents) == 0 {
		return result, nil
	}
	type link struct {
		ParentID, AssetID uuid.UUID
		Position          int
	}
	var rows []link
	if err := a.db.WithContext(ctx).Table(a.table).Select(a.column+" AS parent_id, asset_id, position").Where(a.column+" IN ?", parents).Order(a.column + ", position").Scan(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.AssetID)
	}
	media, err := a.media.ReadMedia(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if view, ok := media[row.AssetID]; ok {
			view.Position = row.Position
			result[row.ParentID] = append(result[row.ParentID], view)
		}
	}
	return result, nil
}
