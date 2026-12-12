package repository_test

import (
	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/repository"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/utils/enum"
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestAssetRepositoryRejectsMissingAndForeignConfirmAndPersistsPath(t *testing.T) {
	db := testutil.Postgres(t)
	if err := db.AutoMigrate(&model.MediaAsset{}); err != nil {
		t.Fatal(err)
	}
	actor, id := uuid.New(), uuid.New()
	repo := repository.NewAssetRepository(db)
	row := &model.MediaAsset{UploaderId: &actor, ObjectPath: "COMMENT/" + id.String() + ".png", ContentType: "image/png", SizeBytes: 331, Status: enum.PENDING}
	assetID, err := repo.CreatePendingAsset(t.Context(), row)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.MediaAsset{}); err != nil {
		t.Fatal(err)
	}
	stored, err := repo.FindOwnedAsset(t.Context(), actor, *assetID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.ObjectPath != row.ObjectPath || stored.Url != "" {
		t.Fatal("path lost or signed URL persisted")
	}
	for _, scope := range [][2]uuid.UUID{{uuid.New(), *assetID}, {actor, uuid.New()}} {
		if err := repo.ConfirmOwnedAsset(t.Context(), scope[0], scope[1]); !errors.Is(err, service.ErrAssetNotFound) {
			t.Fatalf("missing/foreign confirm: %v", err)
		}
	}
	for range 2 {
		if err := repo.ConfirmOwnedAsset(t.Context(), actor, *assetID); err != nil {
			t.Fatal(err)
		}
	}
	stored, err = repo.FindOwnedAsset(t.Context(), actor, *assetID)
	if err != nil || stored.Status != enum.PROCESSING {
		t.Fatalf("confirmation did not persist: %+v %v", stored, err)
	}
}

func TestAssetDeletionPersistsIntentAndBlocksConfirmAndReferencedRows(t *testing.T) {
	db := testutil.Postgres(t)
	if err := db.AutoMigrate(&model.MediaAsset{}); err != nil {
		t.Fatal(err)
	}
	actor := uuid.New()
	repo := repository.NewAssetRepository(db)
	row := &model.MediaAsset{UploaderId: &actor, ObjectPath: "COMMENT/" + uuid.NewString() + ".png", ContentType: "image/png", SizeBytes: 331, Status: enum.PENDING}
	id, err := repo.CreatePendingAsset(t.Context(), row)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.BeginOwnedAssetDeletion(t.Context(), uuid.New(), *id); !errors.Is(err, service.ErrAssetNotFound) {
		t.Fatalf("foreign delete: %v", err)
	}
	ref := uuid.New()
	if err := db.Model(row).Update("reference_id", ref).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.BeginOwnedAssetDeletion(t.Context(), actor, *id); !errors.Is(err, service.ErrAssetConflict) {
		t.Fatalf("referenced delete: %v", err)
	}
	if err := db.Model(row).Update("reference_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		pending, err := repo.BeginOwnedAssetDeletion(t.Context(), actor, *id)
		if err != nil || pending.Status != enum.DELETING || pending.ObjectPath != row.ObjectPath {
			t.Fatalf("deletion intent: %+v %v", pending, err)
		}
	}
	if err := repo.ConfirmOwnedAsset(t.Context(), actor, *id); !errors.Is(err, service.ErrAssetConflict) {
		t.Fatalf("confirm resurrected deletion: %v", err)
	}
	for range 2 {
		if err := repo.CompleteOwnedAssetDeletion(t.Context(), actor, *id); err != nil {
			t.Fatal(err)
		}
	}
	deleted, err := repo.BeginOwnedAssetDeletion(t.Context(), actor, *id)
	if err != nil || deleted.Status != enum.DELETED {
		t.Fatalf("deleted retry: %+v %v", deleted, err)
	}
	if err := repo.CompleteOwnedAssetDeletion(t.Context(), actor, uuid.New()); !errors.Is(err, service.ErrAssetNotFound) {
		t.Fatalf("missing completion: %v", err)
	}
}
