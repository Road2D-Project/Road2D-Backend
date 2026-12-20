// Package access exposes transaction-bound Social lifecycle effects.
package access

import (
	assetAccess "Road-To-Destination-BE/module/asset/access"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// DeleteTripPosts runs after locking the parent trip and before deleting it.
// Tombstones retain retry identity; ratings and media deletion intent commit
// with the Trip deletion. Recruitment posts become unavailable via their FK.
func DeleteTripPosts(ctx context.Context, tx *gorm.DB, tripID uuid.UUID) error {
	if !tx.Migrator().HasTable("posts") {
		return nil
	}
	var posts []postModel.Post
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("trip_id=? AND type='trip' AND deleted_at IS NULL", tripID).Order("id").Find(&posts).Error; err != nil {
		return err
	}
	if len(posts) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(posts))
	for _, post := range posts {
		ids = append(ids, post.ID)
	}
	var assetRows []struct{ AssetID uuid.UUID }
	if err := tx.WithContext(ctx).Raw(`SELECT asset_id FROM post_assets WHERE post_id IN ?
 UNION SELECT ca.asset_id FROM comment_assets ca JOIN post_comments c ON c.id=ca.comment_id WHERE c.post_id IN ?`, ids, ids).Scan(&assetRows).Error; err != nil {
		return err
	}
	assets := make([]uuid.UUID, 0, len(assetRows))
	for _, row := range assetRows {
		assets = append(assets, row.AssetID)
	}
	if err := assetAccess.NewContentAssets(tx).RetireAssets(ctx, assets); err != nil {
		return err
	}
	for _, statement := range []string{
		"DELETE FROM post_ratings WHERE post_id IN ?",
		"DELETE FROM post_assets WHERE post_id IN ?",
		"DELETE FROM comment_assets WHERE comment_id IN (SELECT id FROM post_comments WHERE post_id IN ?)",
	} {
		if err := tx.WithContext(ctx).Exec(statement, ids).Error; err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	return tx.WithContext(ctx).Model(&postModel.Post{}).Where("id IN ?", ids).Updates(map[string]any{
		"deleted_at": now, "body": "", "trip_id": nil, "location_id": nil, "has_trip_attachment": false,
		"trip_display_fields": "[]", "revision": gorm.Expr("revision+1"),
	}).Error
}
