package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
)

type AttachmentAuthorizers []AttachmentReadAuthorizer

func (readers AttachmentAuthorizers) AuthorizeAttachmentRead(ctx context.Context, viewer, asset uuid.UUID) error {
	for _, reader := range readers {
		err := reader.AuthorizeAttachmentRead(ctx, viewer, asset)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrAssetNotFound) {
			return err
		}
	}
	return ErrAssetNotFound
}
