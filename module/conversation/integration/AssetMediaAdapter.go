package integration

import (
	assetAccess "Road-To-Destination-BE/module/asset/access"
	assetService "Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/conversation/model/response"
	"Road-To-Destination-BE/module/conversation/service"
	"Road-To-Destination-BE/module/objectStorage"
	"context"
	"errors"
	"github.com/google/uuid"
)

type MessageAssetSource interface {
	ClaimMessageAssets(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error
	RetireAssets(context.Context, []uuid.UUID) error
	ReadAssets(context.Context, []uuid.UUID) ([]assetAccess.AssetInfo, error)
}
type AssetSigner interface {
	DownloadURL(context.Context, string, string) (string, error)
}
type AssetMediaAdapter struct {
	source MessageAssetSource
	signer AssetSigner
}

const maxAttachmentBytes int64 = 100_000_000

func NewAssetMediaAdapter(source MessageAssetSource, signer AssetSigner) *AssetMediaAdapter {
	return &AssetMediaAdapter{source, signer}
}
func mapMediaError(err error) error {
	switch {
	case errors.Is(err, assetService.ErrAssetNotFound):
		return service.ErrForbidden
	case errors.Is(err, assetService.ErrAssetConflict):
		return service.ErrConflict
	case errors.Is(err, assetService.ErrInvalidInput):
		return service.ErrInvalidInput
	default:
		return err
	}
}
func (a *AssetMediaAdapter) ClaimMedia(ctx context.Context, actor, conversation uuid.UUID, ids []uuid.UUID) error {
	if err := a.source.ClaimMessageAssets(ctx, actor, conversation, ids); err != nil {
		return mapMediaError(err)
	}
	rows, err := a.source.ReadAssets(ctx, ids)
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return service.ErrConflict
	}
	var total int64
	for _, row := range rows {
		if _, ok := objectStorage.MediaExt(row.ContentType); !ok || row.SizeBytes <= 0 || row.SizeBytes > maxAttachmentBytes-total {
			return service.ErrInvalidInput
		}
		total += row.SizeBytes
	}
	return nil
}
func (a *AssetMediaAdapter) RetireMedia(ctx context.Context, ids []uuid.UUID) error {
	return mapMediaError(a.source.RetireAssets(ctx, ids))
}
func (a *AssetMediaAdapter) ReadMedia(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]response.MessageAsset, error) {
	rows, err := a.source.ReadAssets(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := map[uuid.UUID]response.MessageAsset{}
	for _, row := range rows {
		url, err := a.signer.DownloadURL(ctx, assetService.ASSET_NAMESPACE, row.ObjectPath)
		if err != nil {
			return nil, err
		}
		result[row.ID] = response.MessageAsset{AssetID: row.ID, URL: url, AssetName: row.AssetName, ContentType: row.ContentType, SizeBytes: row.SizeBytes}
	}
	return result, nil
}
