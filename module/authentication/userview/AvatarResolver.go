// Package userview resolves public user images only after the owning response
// has passed its authorization checks. Storage keys never enter response DTOs.
package userview

import (
	"context"

	"Road-To-Destination-BE/module/objectStorage"
	"github.com/google/uuid"
)

type AvatarTarget struct {
	UserID uuid.UUID
	URL    **string
}

type AvatarReader interface {
	FindAvatarPaths(context.Context, []uuid.UUID) (map[uuid.UUID]*string, error)
}

type ImageSigner interface {
	DownloadURL(context.Context, string, string) (string, error)
}

type AvatarResolver struct {
	users  AvatarReader
	images ImageSigner
}

func NewAvatarResolver(users AvatarReader, images ImageSigner) *AvatarResolver {
	return &AvatarResolver{users: users, images: images}
}

// Resolve loads each user once and signs each avatar once per response, even
// when the same author appears on many items. No signed URLs are cached.
func (r *AvatarResolver) Resolve(ctx context.Context, targets []AvatarTarget) error {
	if len(targets) == 0 || r == nil {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(targets))
	seen := make(map[uuid.UUID]bool, len(targets))
	for _, target := range targets {
		if target.URL == nil {
			continue
		}
		*target.URL = nil
		if target.UserID != uuid.Nil && !seen[target.UserID] {
			seen[target.UserID] = true
			ids = append(ids, target.UserID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	paths, err := r.users.FindAvatarPaths(ctx, ids)
	if err != nil {
		return err
	}
	urls := make(map[uuid.UUID]*string, len(paths))
	for id, path := range paths {
		if path == nil || *path == "" {
			continue
		}
		if err := objectStorage.ValidateOwnedPath(id.String(), *path); err != nil {
			return err
		}
		if r.images == nil {
			return objectStorage.ErrNotConfigured
		}
		url, err := r.images.DownloadURL(ctx, objectStorage.AvatarNamespace, *path)
		if err != nil {
			return err
		}
		urls[id] = &url
	}
	for _, target := range targets {
		if target.URL != nil {
			*target.URL = urls[target.UserID]
		}
	}
	return nil
}
