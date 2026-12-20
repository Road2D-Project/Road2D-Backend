package integration_test

import (
	assetAccess "Road-To-Destination-BE/module/asset/access"
	"Road-To-Destination-BE/module/conversation/integration"
	"Road-To-Destination-BE/module/conversation/service"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type messageAssetSourceStub struct{ rows []assetAccess.AssetInfo }

func (s *messageAssetSourceStub) ClaimMessageAssets(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error {
	return nil
}
func (s *messageAssetSourceStub) RetireAssets(context.Context, []uuid.UUID) error { return nil }
func (s *messageAssetSourceStub) ReadAssets(context.Context, []uuid.UUID) ([]assetAccess.AssetInfo, error) {
	return s.rows, nil
}

func TestMessageAccepts50MBImagesAndEnforces100MBCombined(t *testing.T) {
	source := &messageAssetSourceStub{rows: []assetAccess.AssetInfo{
		{ID: uuid.New(), ContentType: "image/jpeg", SizeBytes: 50_000_000},
		{ID: uuid.New(), ContentType: "image/jpeg", SizeBytes: 50_000_000},
	}}
	adapter := integration.NewAssetMediaAdapter(source, nil)
	ids := []uuid.UUID{source.rows[0].ID, source.rows[1].ID}
	if err := adapter.ClaimMedia(t.Context(), uuid.New(), uuid.New(), ids); err != nil {
		t.Fatalf("100 MB rejected: %v", err)
	}
	source.rows = append(source.rows, assetAccess.AssetInfo{ID: uuid.New(), ContentType: "image/png", SizeBytes: 1})
	ids = append(ids, source.rows[2].ID)
	if err := adapter.ClaimMedia(t.Context(), uuid.New(), uuid.New(), ids); !errors.Is(err, service.ErrInvalidInput) {
		t.Fatalf("over 100 MB accepted: %v", err)
	}
}
