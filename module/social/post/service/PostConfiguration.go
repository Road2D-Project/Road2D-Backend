package service

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/model/request"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func validatePostConfiguration(kind enum.PostType, trip *uuid.UUID, recruitment *enum.PostRecruitmentType, fields []enum.TripDisplayField) error {
	if err := validatePostMetadata(kind, recruitment, fields); err != nil {
		return err
	}
	if (kind == enum.PostTypeNormal && trip != nil) || (kind != enum.PostTypeNormal && trip == nil) {
		return common.ErrInvalidInput
	}
	return nil
}

// Legacy retries retain their original payload identity across the type backfill.
// New publishing metadata or a different stored type must never match that shape.
func matchesLegacyPostAttempt(post *model.Post, in request.CreatePostRequest, body string, assets []uuid.UUID) bool {
	if post.Type != in.Type || in.RecruitmentType != nil || len(in.TripDisplayFields) != 0 {
		return false
	}
	legacy, err := common.RequestHash(struct {
		Body               string
		Audience           any
		TripID, LocationID *uuid.UUID
		AssetIDs           []uuid.UUID
	}{body, *in.Audience, in.TripID, in.LocationID, assets})
	return err == nil && post.RequestHash == legacy
}

// Existing unavailable attachments remain editable/archivable without binding a
// new Trip. Only creation requires a live trip id; that identity is immutable.
func validatePostMetadata(kind enum.PostType, recruitment *enum.PostRecruitmentType, fields []enum.TripDisplayField) error {
	if !kind.IsAPostType() {
		return common.ErrInvalidInput
	}
	switch kind {
	case enum.PostTypeNormal:
		if recruitment != nil || len(fields) > 0 {
			return common.ErrInvalidInput
		}
	case enum.PostTypeRecruitment:
		if recruitment == nil || !recruitment.IsAPostRecruitmentType() || len(fields) > 0 {
			return common.ErrInvalidInput
		}
	case enum.PostTypeTrip:
		if recruitment != nil {
			return common.ErrInvalidInput
		}
	}
	seen := map[enum.TripDisplayField]bool{}
	for _, field := range fields {
		if !field.IsATripDisplayField() || seen[field] {
			return common.ErrInvalidInput
		}
		seen[field] = true
	}
	return nil
}
