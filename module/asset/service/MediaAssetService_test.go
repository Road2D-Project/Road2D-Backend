package service_test

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/model/request"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/objectStorage"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"github.com/google/uuid"
	"strings"
	"testing"
	"time"
)

type assetRecords struct {
	row         *model.MediaAsset
	insertErr   error
	confirms    int
	completeErr error
}

type messageScopePolicy struct{ err error }

func (p *messageScopePolicy) AuthorizeMessageUpload(context.Context, uuid.UUID, uuid.UUID) error {
	return p.err
}
func TestMessageUploadRequiresConversationAndCurrentMembership(t *testing.T) {
	actor, conversation := uuid.New(), uuid.New()
	records, storage := &assetRecords{}, &assetStorage{}
	policy := &messageScopePolicy{}
	svc := service.NewAssetMediaService(records, storage).WithMessageUploads(policy)
	in := uploadInput()
	support := enum.MESSAGE
	in.AccessSupport = &support
	if _, err := svc.CreatePendingAsset(t.Context(), actor, in); !errors.Is(err, service.ErrInvalidInput) {
		t.Fatalf("unscoped upload: %v", err)
	}
	in.ConversationID = &conversation
	policy.err = service.ErrAssetNotFound
	if _, err := svc.CreatePendingAsset(t.Context(), actor, in); !errors.Is(err, service.ErrAssetNotFound) {
		t.Fatalf("unauthorized upload: %v", err)
	}
	policy.err = nil
	out, err := svc.CreatePendingAsset(t.Context(), actor, in)
	if err != nil || records.row.ReservedConversationID == nil || *records.row.ReservedConversationID != conversation {
		t.Fatalf("reservation: %v", err)
	}
	policy.err = service.ErrAssetNotFound
	if _, err := svc.Confirm(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrAssetNotFound) || storage.headCalls != 0 {
		t.Fatalf("lost membership confirm: %v", err)
	}
	records.row.Status = enum.READY
	if _, err := svc.GetAsset(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrAssetNotFound) || storage.viewCalls != 0 {
		t.Fatalf("uploader bypass: %v", err)
	}
}

type attachmentPolicy struct {
	err   error
	calls int
}

func (p *attachmentPolicy) AuthorizeAttachmentRead(context.Context, uuid.UUID, uuid.UUID) error {
	p.calls++
	return p.err
}

func TestAttachedAssetReadsUseParentPolicyIncludingForUploader(t *testing.T) {
	owner, viewer := uuid.New(), uuid.New()
	claimed := time.Now()
	records := &assetRecords{row: &model.MediaAsset{UploaderId: &owner, Status: enum.READY, ObjectPath: "POST/photo.png", ClaimedAt: &claimed}}
	records.row.ID = uuid.New()
	storage := &assetStorage{}
	policy := &attachmentPolicy{err: service.ErrAssetNotFound}
	svc := service.NewAssetMediaService(records, storage).WithAttachmentReads(policy)
	if _, err := svc.GetAsset(t.Context(), owner, records.row.ID); !errors.Is(err, service.ErrAssetNotFound) || storage.viewCalls != 0 {
		t.Fatalf("uploader bypass: %v", err)
	}
	policy.err = nil
	if out, err := svc.GetAsset(t.Context(), viewer, records.row.ID); err != nil || out.URL == "" {
		t.Fatalf("authorized viewer denied: %v", err)
	}
	records.row.Status = enum.DELETING
	if _, err := svc.GetAsset(t.Context(), viewer, records.row.ID); !errors.Is(err, service.ErrAssetNotFound) || storage.viewCalls != 1 {
		t.Fatalf("retired asset signed: %v", err)
	}
	if policy.calls != 2 {
		t.Fatal("retired state must be denied before parent lookup")
	}
}

func (r *assetRecords) BeginOwnedAssetDeletion(ctx context.Context, actor, id uuid.UUID) (*model.MediaAsset, error) {
	row, err := r.FindOwnedAsset(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if row.Status == enum.DELETED {
		return row, nil
	}
	if row.ReferenceId != nil {
		return nil, service.ErrAssetConflict
	}
	if row.ObjectPath == "" {
		return nil, service.ErrLegacyAsset
	}
	row.Status = enum.DELETING
	return row, nil
}
func (r *assetRecords) CompleteOwnedAssetDeletion(context.Context, uuid.UUID, uuid.UUID) error {
	if r.completeErr != nil {
		return r.completeErr
	}
	r.row.Status = enum.DELETED
	return nil
}

func (r *assetRecords) CreatePendingAsset(_ context.Context, row *model.MediaAsset) (*uuid.UUID, error) {
	if r.insertErr != nil {
		return nil, r.insertErr
	}
	copy := *row
	r.row = &copy
	return &row.ID, nil
}
func (r *assetRecords) FindOwnedAsset(_ context.Context, actor, id uuid.UUID) (*model.MediaAsset, error) {
	if r.row == nil || r.row.ID != id || r.row.UploaderId == nil || *r.row.UploaderId != actor {
		return nil, service.ErrAssetNotFound
	}
	return r.row, nil
}

func (r *assetRecords) FindAsset(_ context.Context, id uuid.UUID) (*model.MediaAsset, error) {
	if r.row == nil || r.row.ID != id {
		return nil, service.ErrAssetNotFound
	}
	return r.row, nil
}
func (r *assetRecords) ConfirmOwnedAsset(context.Context, uuid.UUID, uuid.UUID) error {
	r.confirms++
	r.row.Status = enum.PROCESSING
	return nil
}

type assetStorage struct {
	path                   string
	signErr, headErr       error
	info                   objectStorage.ObjectInfo
	headCalls              int
	viewCalls, deleteCalls int
	viewErr, deleteErr     error
}

func (s *assetStorage) DownloadURL(_ context.Context, namespace, path string) (string, error) {
	s.viewCalls++
	s.path = path
	return "https://example.test/temporary-get", s.viewErr
}
func (s *assetStorage) Delete(_ context.Context, namespace string, paths []string) error {
	s.deleteCalls++
	s.path = paths[0]
	return s.deleteErr
}

func (*assetStorage) ValidateSignedUpload(options objectStorage.SignOptions) error {
	return (objectStorage.MediaPolicy{MaxImageBytes: 5000000, MaxVideoBytes: 25000000, MaxAudioBytes: 5000000}).Validate(options.ContentType, options.SizeBytes)
}
func (s *assetStorage) SignUpload(_ context.Context, namespace, path string, options objectStorage.SignOptions) (objectStorage.SignedUpload, error) {
	s.path = path
	return objectStorage.SignedUpload{URL: "https://example.test/temporary-put", Path: path, Method: "PUT"}, s.signErr
}
func (s *assetStorage) HeadObject(_ context.Context, namespace, path string) (objectStorage.ObjectInfo, error) {
	s.headCalls++
	s.path = path
	return s.info, s.headErr
}
func uploadInput() request.UploadRequest {
	support := enum.COMMENT
	return request.UploadRequest{ContentType: "image/png", AssetName: "photo.png", SizeBytes: 331, AccessSupport: &support}
}

func TestAssetUploadStoresObjectPathAndUsesAuthenticatedUploader(t *testing.T) {
	actor, spoofed := uuid.New(), uuid.New()
	repo, storage := &assetRecords{}, &assetStorage{}
	svc := service.NewAssetMediaService(repo, storage)
	in := uploadInput()
	in.UploaderId = &spoofed
	out, err := svc.CreatePendingAsset(t.Context(), actor, in)
	if err != nil {
		t.Fatal(err)
	}
	if repo.row.UploaderId == nil || *repo.row.UploaderId != actor {
		t.Fatal("request uploader overrode authenticated identity")
	}
	if repo.row.ObjectPath != "staging/COMMENT/"+out.AssetId.String()+".png" || repo.row.ObjectPath != storage.path || repo.row.Url != "" || strings.Contains(repo.row.ObjectPath, "https://") {
		t.Fatal("database must store object path, never upload URL")
	}
	if out.URL == "" || repo.row.AssetName != "photo.png" {
		t.Fatal("lost signed URL or original filename")
	}
}

func TestAssetUploadFailuresDoNotExposeURLOrStrandRows(t *testing.T) {
	actor := uuid.New()
	repo, storage := &assetRecords{}, &assetStorage{}
	svc := service.NewAssetMediaService(repo, storage)
	for _, in := range []request.UploadRequest{{}, {ContentType: "image/png", AssetName: "photo.png", SizeBytes: 331}} {
		if _, err := svc.CreatePendingAsset(t.Context(), actor, in); !errors.Is(err, service.ErrInvalidInput) {
			t.Fatalf("nil purpose: %v", err)
		}
	}
	in := uploadInput()
	in.SizeBytes = 0
	if _, err := svc.CreatePendingAsset(t.Context(), actor, in); !errors.Is(err, objectStorage.ErrInvalidSize) {
		t.Fatalf("size validation: %v", err)
	}
	storage.signErr = objectStorage.ErrNotConfigured
	if out, err := svc.CreatePendingAsset(t.Context(), actor, uploadInput()); out != nil || !errors.Is(err, objectStorage.ErrNotConfigured) || repo.row != nil {
		t.Fatal("failed signing inserted a row")
	}
	storage.signErr = nil
	dbErr := errors.New("database failure")
	repo.insertErr = dbErr
	if out, err := svc.CreatePendingAsset(t.Context(), actor, uploadInput()); out != nil || !errors.Is(err, dbErr) {
		t.Fatal("DB error lost or signed URL exposed")
	}
}

func TestAssetConfirmRequiresOwnershipAndMatchingStoredMetadata(t *testing.T) {
	actor := uuid.New()
	repo, storage := &assetRecords{}, &assetStorage{}
	svc := service.NewAssetMediaService(repo, storage)
	out, err := svc.CreatePendingAsset(t.Context(), actor, uploadInput())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{out.AssetId, uuid.New()} {
		if _, err := svc.Confirm(t.Context(), uuid.New(), id); !errors.Is(err, service.ErrAssetNotFound) {
			t.Fatalf("foreign/missing asset: %v", err)
		}
	}
	if storage.headCalls != 0 {
		t.Fatal("foreign asset reached storage")
	}
	storage.headErr = objectStorage.ErrNotUploaded
	if _, err := svc.Confirm(t.Context(), actor, out.AssetId); !errors.Is(err, objectStorage.ErrNotUploaded) {
		t.Fatal(err)
	}
	storage.headErr = nil
	for _, info := range []objectStorage.ObjectInfo{{ContentType: "image/png", SizeBytes: 999}, {ContentType: "image/jpeg", SizeBytes: 331}} {
		storage.info = info
		if _, err := svc.Confirm(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrMetadataMismatch) {
			t.Fatalf("mismatch accepted: %v", err)
		}
	}
	if repo.confirms != 0 || repo.row.Status != enum.PENDING {
		t.Fatal("unverified file was confirmed")
	}
	storage.info = objectStorage.ObjectInfo{ContentType: "image/png", SizeBytes: 331}
	for range 2 {
		if _, err := svc.Confirm(t.Context(), actor, out.AssetId); err != nil {
			t.Fatal(err)
		}
	}
	if repo.confirms != 1 || storage.path != repo.row.ObjectPath {
		t.Fatal("confirm retry not idempotent or wrong object inspected")
	}
	repo.row.ObjectPath = ""
	if _, err := svc.Confirm(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrLegacyAsset) {
		t.Fatal("legacy URL treated as object key")
	}
}

func TestAssetGetSignsOnlyReadyOwnedAssetsAndHidesKeys(t *testing.T) {
	actor := uuid.New()
	repo, storage := &assetRecords{}, &assetStorage{}
	svc := service.NewAssetMediaService(repo, storage)
	out, err := svc.CreatePendingAsset(t.Context(), actor, uploadInput())
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []enum.AssetStatus{enum.PENDING, enum.CONFIRMED, enum.PROCESSING, enum.REJECTED} {
		repo.row.Status = status
		pending, err := svc.GetAsset(t.Context(), actor, out.AssetId)
		if err != nil || pending.URL != "" || pending.URLExpiresAt != nil || storage.viewCalls != 0 {
			t.Fatalf("%s exposed a viewing URL: %v", status, err)
		}
	}
	if _, err := svc.GetAsset(t.Context(), uuid.New(), out.AssetId); !errors.Is(err, service.ErrAssetNotFound) || storage.viewCalls != 0 {
		t.Fatal("foreign asset reached signing")
	}
	repo.row.Status = enum.READY
	view, err := svc.GetAsset(t.Context(), actor, out.AssetId)
	if err != nil || view.URL == "" || view.URLExpiresAt == nil || view.AssetName != "photo.png" || storage.path != repo.row.ObjectPath {
		t.Fatalf("get: %+v %v", view, err)
	}
	storage.viewErr = objectStorage.ErrSignFailed
	if view, err := svc.GetAsset(t.Context(), actor, out.AssetId); view != nil || !errors.Is(err, objectStorage.ErrSignFailed) {
		t.Fatal("sign failure lost")
	}
	repo.row.Status = enum.DELETING
	if _, err := svc.GetAsset(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrAssetNotFound) {
		t.Fatal("deleting asset remained visible")
	}
}

func TestAssetDeleteRetainsIntentAndRetriesStorageAndDatabaseFailures(t *testing.T) {
	actor := uuid.New()
	repo, storage := &assetRecords{}, &assetStorage{}
	svc := service.NewAssetMediaService(repo, storage)
	out, err := svc.CreatePendingAsset(t.Context(), actor, uploadInput())
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAsset(t.Context(), uuid.New(), out.AssetId); !errors.Is(err, service.ErrAssetNotFound) || storage.deleteCalls != 0 {
		t.Fatal("foreign deletion reached storage")
	}
	reference := uuid.New()
	repo.row.ReferenceId = &reference
	if err := svc.DeleteAsset(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrAssetConflict) || storage.deleteCalls != 0 {
		t.Fatal("attached asset deleted")
	}
	repo.row.ReferenceId = nil
	storage.deleteErr = objectStorage.ErrDeleteFailed
	if err := svc.DeleteAsset(t.Context(), actor, out.AssetId); !errors.Is(err, objectStorage.ErrDeleteFailed) || repo.row.Status != enum.DELETING {
		t.Fatal("delete failure lost durable intent")
	}
	if _, err := svc.Confirm(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrAssetConflict) {
		t.Fatal("confirm resurrected deleting asset")
	}
	storage.deleteErr = nil
	dbErr := errors.New("complete failed")
	repo.completeErr = dbErr
	if err := svc.DeleteAsset(t.Context(), actor, out.AssetId); !errors.Is(err, dbErr) || repo.row.Status != enum.DELETING {
		t.Fatal("completion failure lost retry state")
	}
	repo.completeErr = nil
	if err := svc.DeleteAsset(t.Context(), actor, out.AssetId); err != nil || repo.row.Status != enum.DELETED || storage.path != repo.row.ObjectPath {
		t.Fatalf("retry: %v", err)
	}
	calls := storage.deleteCalls
	if err := svc.DeleteAsset(t.Context(), actor, out.AssetId); err != nil || storage.deleteCalls != calls {
		t.Fatal("repeated delete not idempotent")
	}
	if _, err := svc.GetAsset(t.Context(), actor, out.AssetId); !errors.Is(err, service.ErrAssetNotFound) {
		t.Fatal("deleted asset remained visible")
	}
}
