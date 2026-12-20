package integration

import (
	assetAccess "Road-To-Destination-BE/module/asset/access"
	assetService "Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/social/internal/common"

	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

type AssetSource interface {
	ClaimAssets(context.Context, uuid.UUID, []uuid.UUID) error
	RetireAssets(context.Context, []uuid.UUID) error
	ReadAssets(context.Context, []uuid.UUID) ([]assetAccess.AssetInfo, error)
}
type AssetURLSigner interface {
	DownloadURL(context.Context, string, string) (string, error)
}
type AssetAdapter struct {
	source AssetSource
	signer AssetURLSigner
}

const maxAttachmentBytes int64 = 100_000_000

func NewAssetAdapter(source AssetSource, signer AssetURLSigner) *AssetAdapter {
	return &AssetAdapter{source, signer}
}
func (a *AssetAdapter) ClaimMedia(ctx context.Context, actor uuid.UUID, added, all []uuid.UUID) error {
	if err := a.source.ClaimAssets(ctx, actor, added); err != nil {
		return mapAssetError(err)
	}
	// Social owns this policy; the shared Asset facade also supports other media.
	// Include retained attachments when checking the final size of an edit.
	rows, err := a.source.ReadAssets(ctx, all)
	if err != nil {
		return mapAssetError(err)
	}
	if len(rows) != len(all) {
		return common.ErrConflict
	}
	for _, row := range rows {
		if !strings.HasPrefix(row.ContentType, "image/") && !strings.HasPrefix(row.ContentType, "video/") {
			return common.ErrInvalidInput
		}
	}
	var total int64
	for _, row := range rows {
		if row.SizeBytes <= 0 || row.SizeBytes > maxAttachmentBytes-total {
			return common.ErrInvalidInput
		}
		total += row.SizeBytes
	}
	return nil
}
func (a *AssetAdapter) RetireMedia(ctx context.Context, ids []uuid.UUID) error {
	return mapAssetError(a.source.RetireAssets(ctx, ids))
}
func (a *AssetAdapter) ReadMedia(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]common.MediaAssetView, error) {
	rows, err := a.source.ReadAssets(ctx, ids)
	if err != nil {
		return nil, mapAssetError(err)
	}
	result := map[uuid.UUID]common.MediaAssetView{}
	for _, row := range rows {
		url, err := a.signer.DownloadURL(ctx, assetService.ASSET_NAMESPACE, row.ObjectPath)
		if err != nil {
			return nil, common.ErrMediaUnavailable
		}
		result[row.ID] = common.MediaAssetView{AssetID: row.ID, URL: url, AssetName: row.AssetName, ContentType: row.ContentType, SizeBytes: row.SizeBytes}
	}
	return result, nil
}
func mapAssetError(err error) error {
	switch {
	case errors.Is(err, assetService.ErrAssetNotFound):
		return common.ErrNotFound
	case errors.Is(err, assetService.ErrAssetConflict):
		return common.ErrConflict
	case errors.Is(err, assetService.ErrInvalidInput):
		return common.ErrInvalidInput
	default:
		return err
	}
}
