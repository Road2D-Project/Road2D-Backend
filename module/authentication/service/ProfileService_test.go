package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/authentication/model/request"
	"Road-To-Destination-BE/module/share"
	"github.com/google/uuid"
)

type profileUpdaterStub struct {
	calls   int
	actor   uuid.UUID
	changes model.UserProfileChanges
	err     error
}

func (r *profileUpdaterStub) UpdateUserProfile(_ context.Context, actor uuid.UUID, changes model.UserProfileChanges) error {
	r.calls++
	r.actor, r.changes = actor, changes
	return r.err
}

func TestProfileUpdateTrimsPreservesOmittedFieldsAndClearsExplicitNull(t *testing.T) {
	actor := uuid.New()
	store := &profileUpdaterStub{}
	svc := NewProfileService(store)
	in := request.UpdateUserProfileRequest{
		DisplayName: share.Optional[string]{Present: true, Value: "  Nguyễn Tấn Đạt  "},
		Bio:         share.Optional[string]{Present: true, Null: true},
		VehicleNote: share.Optional[string]{Present: true, Value: "  "},
	}
	if err := svc.UpdateProfile(t.Context(), actor, in); err != nil {
		t.Fatal(err)
	}
	got := store.changes
	if store.actor != actor || store.calls != 1 || got.DisplayName == nil || *got.DisplayName != "Nguyễn Tấn Đạt" || got.Bio == nil || *got.Bio != "" || got.VehicleName != nil || got.VehicleNote == nil || *got.VehicleNote != "" {
		t.Fatalf("unexpected profile changes: %+v", got)
	}
}

func TestProfileUpdateRejectsInvalidFieldsWithoutWriting(t *testing.T) {
	for _, body := range []string{
		`{}`, `null`, `{"bio":123}`, `{"displayName":true}`, `{"vehicleName":[]}`, `{"vehicleNote":{}}`,
		`{"bio":"zero\u0000byte"}`,
		`{"displayName":"` + strings.Repeat("đ", 101) + `"}`,
		`{"bio":"` + strings.Repeat("ể", 501) + `"}`,
		`{"vehicleName":"` + strings.Repeat("x", 101) + `"}`,
		`{"vehicleNote":"` + strings.Repeat("x", 201) + `"}`,
		`{"displayName":"Valid","bio":false}`,
	} {
		t.Run(body[:min(len(body), 40)], func(t *testing.T) {
			store := &profileUpdaterStub{}
			var in request.UpdateUserProfileRequest
			if err := json.Unmarshal([]byte(body), &in); err != nil {
				return // Invalid JSON field types are rejected during binding.
			}
			if err := NewProfileService(store).UpdateProfile(t.Context(), uuid.New(), in); !errors.Is(err, ErrInvalidProfile) || store.calls != 0 {
				t.Fatalf("invalid profile reached persistence: %v, calls=%d", err, store.calls)
			}
		})
	}
}

func TestProfileUpdateAcceptsUnicodeLimitsAndPropagatesPersistenceError(t *testing.T) {
	wantErr := errors.New("database unavailable")
	store := &profileUpdaterStub{err: wantErr}
	encode := func(s string) share.Optional[string] { return share.Optional[string]{Present: true, Value: s} }
	in := request.UpdateUserProfileRequest{DisplayName: encode(strings.Repeat("đ", 100)), Bio: encode(strings.Repeat("ể", 500)), VehicleName: encode(strings.Repeat("x", 100)), VehicleNote: encode(strings.Repeat("x", 200))}
	if err := NewProfileService(store).UpdateProfile(t.Context(), uuid.New(), in); !errors.Is(err, wantErr) || store.calls != 1 {
		t.Fatalf("valid profile rejected or persistence error lost: %v", err)
	}
	if err := NewProfileService(store).UpdateProfile(t.Context(), uuid.Nil, in); !errors.Is(err, ErrInvalidProfile) || store.calls != 1 {
		t.Fatalf("nil actor reached persistence: %v", err)
	}
}
