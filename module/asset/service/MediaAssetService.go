package service

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/model/request"
	"Road-To-Destination-BE/module/asset/model/response"
	"Road-To-Destination-BE/module/objectStorage"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"github.com/google/uuid"
	"mime"
	"strings"
	"time"
	"unicode/utf8"
)

const ASSET_NAMESPACE = "asset"

type AssetMediaRepository interface {
	FindAsset(context.Context, uuid.UUID) (*model.MediaAsset, error)
	CreatePendingAsset(context.Context, *model.MediaAsset) (*uuid.UUID, error)
	FindOwnedAsset(context.Context, uuid.UUID, uuid.UUID) (*model.MediaAsset, error)
	ConfirmOwnedAsset(context.Context, uuid.UUID, uuid.UUID) error
	BeginOwnedAssetDeletion(context.Context, uuid.UUID, uuid.UUID) (*model.MediaAsset, error)
	CompleteOwnedAssetDeletion(context.Context, uuid.UUID, uuid.UUID) error
}
type AssetStorage interface {
	ValidateSignedUpload(objectStorage.SignOptions) error
	SignUpload(context.Context, string, string, objectStorage.SignOptions) (objectStorage.SignedUpload, error)
	HeadObject(context.Context, string, string) (objectStorage.ObjectInfo, error)
	DownloadURL(context.Context, string, string) (string, error)
	Delete(context.Context, string, []string) error
}
type AssetMediaService struct {
	repo            AssetMediaRepository
	storageClient   AssetStorage
	attachmentReads AttachmentReadAuthorizer
	messageUploads  MessageUploadAuthorizer
}

type MessageUploadAuthorizer interface {
	AuthorizeMessageUpload(context.Context, uuid.UUID, uuid.UUID) error
}

func (svc *AssetMediaService) WithMessageUploads(auth MessageUploadAuthorizer) *AssetMediaService {
	svc.messageUploads = auth
	return svc
}
func (svc *AssetMediaService) authorizeReservation(ctx context.Context, actor uuid.UUID, conversation *uuid.UUID) error {
	if conversation == nil {
		return nil
	}
	if svc.messageUploads == nil {
		return ErrAssetNotFound
	}
	return svc.messageUploads.AuthorizeMessageUpload(ctx, actor, *conversation)
}

type AttachmentReadAuthorizer interface {
	AuthorizeAttachmentRead(context.Context, uuid.UUID, uuid.UUID) error
}

func (svc *AssetMediaService) WithAttachmentReads(reads AttachmentReadAuthorizer) *AssetMediaService {
	svc.attachmentReads = reads
	return svc
}

func NewAssetMediaService(repo AssetMediaRepository, storage AssetStorage) *AssetMediaService {
	return &AssetMediaService{repo: repo, storageClient: storage}
}

func (svc *AssetMediaService) CreatePendingAsset(ctx context.Context, actor uuid.UUID, in request.UploadRequest) (*response.UploadResponse, error) {
	if actor == uuid.Nil || in.AccessSupport == nil || !in.AccessSupport.IsAAssetSupport() || (in.ReferenceId != nil && *in.ReferenceId == uuid.Nil) || (in.OrderInStorage != nil && *in.OrderInStorage < 0) {
		return nil, ErrInvalidInput
	}
	name := strings.TrimSpace(in.AssetName)
	if *in.AccessSupport == enum.MESSAGE {
		if in.ConversationID == nil || *in.ConversationID == uuid.Nil {
			return nil, ErrInvalidInput
		}
		if err := svc.authorizeReservation(ctx, actor, in.ConversationID); err != nil {
			return nil, err
		}
	} else if in.ConversationID != nil {
		return nil, ErrInvalidInput
	}
	if !utf8.ValidString(name) || name == "" || utf8.RuneCountInString(name) > 255 || strings.ContainsAny(name, "/\\\x00\r\n") {
		return nil, ErrInvalidInput
	}
	contentType, _, err := mime.ParseMediaType(in.ContentType)
	if err != nil {
		return nil, objectStorage.ErrUnsupportedType
	}
	options := objectStorage.SignOptions{ContentType: contentType, SizeBytes: in.SizeBytes}
	if err := svc.storageClient.ValidateSignedUpload(options); err != nil {
		return nil, err
	}
	ext, ok := objectStorage.MediaExt(contentType)
	if !ok {
		return nil, objectStorage.ErrUnsupportedType
	}
	id := uuid.New()
	path := "staging/" + in.AccessSupport.String() + "/" + id.String() + ext
	// Signing is local. Never expose the URL unless the pending row is persisted.
	// No external delete is needed when insertion fails: no client has this URL.
	upload, err := svc.storageClient.SignUpload(ctx, ASSET_NAMESPACE, path, options)
	if err != nil {
		return nil, err
	}
	// Legacy reference/order input never establishes an attachment or permission.
	expires := upload.ExpiresAt
	if expires.IsZero() {
		expires = time.Now().UTC().Add(15 * time.Minute)
	}
	asset := &model.MediaAsset{Base: utils.Base{ID: id}, UploaderId: &actor, ObjectPath: path, ContentType: contentType, AssetName: name, SizeBytes: in.SizeBytes, Status: enum.PENDING, UploadExpiresAt: &expires}
	asset.ReservedConversationID = in.ConversationID
	asset.StagingPath = path
	if _, err := svc.repo.CreatePendingAsset(ctx, asset); err != nil {
		return nil, err
	}
	return &response.UploadResponse{SignedUpload: upload, AssetId: id}, nil
}

func (svc *AssetMediaService) Confirm(ctx context.Context, actor, id uuid.UUID) (string, error) {
	if actor == uuid.Nil || id == uuid.Nil {
		return "", ErrInvalidInput
	}
	asset, err := svc.repo.FindOwnedAsset(ctx, actor, id)
	if err != nil {
		return "", err
	}
	if asset.ObjectPath == "" {
		return "", ErrLegacyAsset
	}
	if err := svc.authorizeReservation(ctx, actor, asset.ReservedConversationID); err != nil {
		return "", err
	}
	if asset.Status == enum.READY || asset.Status == enum.PROCESSING {
		return id.String(), nil
	}
	if asset.Status != enum.PENDING && asset.Status != enum.CONFIRMED {
		return "", ErrAssetConflict
	}
	info, err := svc.storageClient.HeadObject(ctx, ASSET_NAMESPACE, asset.ObjectPath)
	if err != nil {
		return "", err
	}
	actual, _, err := mime.ParseMediaType(info.ContentType)
	if err != nil || actual != asset.ContentType || info.SizeBytes != asset.SizeBytes {
		return "", ErrMetadataMismatch
	}
	if err := svc.storageClient.ValidateSignedUpload(objectStorage.SignOptions{ContentType: actual, SizeBytes: info.SizeBytes}); err != nil {
		return "", err
	}
	if err := svc.repo.ConfirmOwnedAsset(ctx, actor, id); err != nil {
		return "", err
	}
	return id.String(), nil
}

func (svc *AssetMediaService) GetAsset(ctx context.Context, actor, id uuid.UUID) (*response.AssetResponse, error) {
	if actor == uuid.Nil || id == uuid.Nil {
		return nil, ErrInvalidInput
	}
	asset, err := svc.repo.FindAsset(ctx, id)
	if err != nil {
		return nil, err
	}
	if asset.Status == enum.DELETED || asset.Status == enum.DELETING {
		return nil, ErrAssetNotFound
	}
	if asset.ClaimedAt != nil {
		if svc.attachmentReads == nil {
			return nil, ErrAssetNotFound
		}
		if err := svc.attachmentReads.AuthorizeAttachmentRead(ctx, actor, id); err != nil {
			return nil, err
		}
	} else if asset.UploaderId == nil || *asset.UploaderId != actor {
		return nil, ErrAssetNotFound
	} else if err := svc.authorizeReservation(ctx, actor, asset.ReservedConversationID); err != nil {
		return nil, err
	}
	view := &response.AssetResponse{AssetID: asset.ID, AssetName: asset.AssetName, ContentType: asset.ContentType, SizeBytes: asset.SizeBytes, Status: asset.Status, CreatedTime: asset.CreatedAt}
	view.RejectionReason = asset.RejectionReason
	if asset.Status == enum.PENDING || asset.Status == enum.PROCESSING || asset.Status == enum.REJECTED || asset.Status == enum.CONFIRMED {
		return view, nil
	}
	if asset.Status != enum.READY {
		return nil, ErrAssetConflict
	}
	if asset.ObjectPath == "" {
		return nil, ErrLegacyAsset
	}
	view.URL, err = svc.storageClient.DownloadURL(ctx, ASSET_NAMESPACE, asset.ObjectPath)
	expires := time.Now().UTC().Add(objectStorage.AssetDownloadLifetime)
	view.URLExpiresAt = &expires
	if err != nil {
		return nil, err
	}
	return view, nil
}

func (svc *AssetMediaService) DeleteAsset(ctx context.Context, actor, id uuid.UUID) error {
	if actor == uuid.Nil || id == uuid.Nil {
		return ErrInvalidInput
	}
	asset, err := svc.repo.BeginOwnedAssetDeletion(ctx, actor, id)
	if err != nil {
		return err
	}
	if asset.Status == enum.DELETED {
		return nil
	}
	if err := svc.storageClient.Delete(ctx, ASSET_NAMESPACE, []string{asset.ObjectPath}); err != nil {
		return err
	}
	return svc.repo.CompleteOwnedAssetDeletion(ctx, actor, id)
}
