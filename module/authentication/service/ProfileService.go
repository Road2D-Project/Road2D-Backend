package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/authentication/model/request"
	"Road-To-Destination-BE/module/share"
	"github.com/google/uuid"
)

var ErrInvalidProfile = errors.New("invalid profile: supply at least one string or null; displayName/vehicleName max 100, bio max 500, vehicleNote max 200 characters")

type UserProfileUpdater interface {
	UpdateUserProfile(context.Context, uuid.UUID, model.UserProfileChanges) error
}

type ProfileService struct{ users UserProfileUpdater }

func NewProfileService(users UserProfileUpdater) *ProfileService {
	return &ProfileService{users: users}
}

func (s *ProfileService) UpdateProfile(ctx context.Context, actor uuid.UUID, in request.UpdateUserProfileRequest) error {
	if actor == uuid.Nil {
		return ErrInvalidProfile
	}
	var changes model.UserProfileChanges
	fields := []struct {
		input  share.Optional[string]
		target **string
		max    int
	}{
		{in.DisplayName, &changes.DisplayName, 100},
		{in.Bio, &changes.Bio, 500},
		{in.VehicleName, &changes.VehicleName, 100},
		{in.VehicleNote, &changes.VehicleNote, 200},
	}
	present := false
	for _, field := range fields {
		if !field.input.Present {
			continue
		}
		text := field.input.Value
		if field.input.Null {
			text = ""
		}
		text = strings.TrimSpace(text)
		if !utf8.ValidString(text) || strings.ContainsRune(text, '\x00') || utf8.RuneCountInString(text) > field.max {
			return ErrInvalidProfile
		}
		*field.target = &text
		present = true
	}
	if !present {
		return ErrInvalidProfile
	}
	return s.users.UpdateUserProfile(ctx, actor, changes)
}
