package controller

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/authentication/model/response"
	"Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/share/configuration"
	followModel "Road-To-Destination-BE/module/social/follow/model"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestProfileHTTPPersistsPartialChangesAndProtectsPrivateFields(t *testing.T) {
	t.Setenv("SECRET_JWT", "profile-access-test-secret-01234567890123456789")
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	owner := model.User{Username: "owner", Email: "owner@example.test", Password: "original-hash", NumberPhone: "0901234567", SessionVersion: 1}
	other := model.User{Username: "other", Email: "other@example.test", Password: "other-hash", SessionVersion: 1}
	for _, user := range []*model.User{&owner, &other} {
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []followModel.UserFollow{{FollowerID: other.ID, FollowingID: owner.ID}, {FollowerID: owner.ID, FollowingID: other.ID}} {
		if err := db.Create(&edge).Error; err != nil {
			t.Fatal(err)
		}
	}
	journey := tripModel.Trip{OwnerID: owner.ID, Name: "completed", Status: enum.TripCompleted, MemberLimit: 15, Visibility: true, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
	if err := db.Create(&journey).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&tripModel.TripMember{TripID: journey.ID, UserID: owner.ID, Role: enum.TripRoleLeader, Status: enum.MembershipActive}).Error; err != nil {
		t.Fatal(err)
	}
	points := []tripModel.Destination{{Name: "start", Lat: 10, Lng: 106, Status: enum.Editing}, {Name: "end", Lat: 11, Lng: 107, Status: enum.Editing}}
	for i := range points {
		if err := db.Create(&points[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	main := tripModel.TripBranch{TripID: journey.ID}
	if err := db.Create(&main).Error; err != nil {
		t.Fatal(err)
	}
	for i := range points {
		if err := db.Create(&tripModel.BranchDestination{TripBranchID: main.ID, DestinationID: points[i].ID, OrderInBranch: i}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&tripModel.Travel{TripID: journey.ID, FromDestinationID: points[0].ID, ToDestinationID: points[1].ID, Vehicle: enum.BIKE, DistanceM: 1350.5}).Error; err != nil {
		t.Fatal(err)
	}
	ctrl := avatarTestController(t)
	ctrl.db = db
	ctrl.rateLimiter = &deniedAccountLimiter{}
	router := gin.New()
	ctrl.RegisterRoutes(router.Group("/v1"))
	send := func(actor *model.User, method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if actor != nil {
			token, err := service.CreateToken(actor)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	read := func(actor *model.User, path string) response.UserProfileResponse {
		t.Helper()
		w := send(actor, "GET", path, "", 200)
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("profile is cacheable")
		}
		var out response.UserProfileResponse
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	path := "/v1/auth/user/me"
	initial := read(&owner, path)
	if initial.DisplayName != owner.Username || initial.ID != owner.ID {
		t.Fatalf("legacy display-name fallback: %+v", initial)
	}
	if initial.FollowerCount != 1 || initial.FollowingCount != 1 || initial.ViewerIsFollowing {
		t.Fatalf("wrong own follow stats: %+v", initial)
	}
	if initial.TotalDistanceM != 1350.5 {
		t.Fatalf("wrong own distance: %+v", initial)
	}
	w := send(&owner, "PATCH", path, `{"displayName":"  Nguyễn Tấn Đạt ","bio":"  Một người thích ngắm biển  ","vehicleName":"Wave tàu","vehicleNote":"63AD-11699"}`, 204)
	if w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("invalid PATCH response")
	}
	got := read(&owner, path)
	if got.DisplayName != "Nguyễn Tấn Đạt" || got.Bio != "Một người thích ngắm biển" || got.VehicleName != "Wave tàu" || got.VehicleNote == nil || *got.VehicleNote != "63AD-11699" || got.Email != owner.Email || got.NumberPhone != owner.NumberPhone || got.Username != owner.Username {
		t.Fatalf("profile was not saved: %+v", got)
	}
	publicPath := "/v1/auth/user/" + owner.ID.String()
	public := read(&other, publicPath)
	if public.FollowerCount != 1 || public.FollowingCount != 1 || !public.ViewerIsFollowing {
		t.Fatalf("wrong other-viewer follow stats: %+v", public)
	}
	if public.TotalDistanceM != 1350.5 {
		t.Fatalf("wrong public distance: %+v", public)
	}
	if public.Bio != got.Bio || public.DisplayName != got.DisplayName || public.VehicleName != got.VehicleName || public.Email != "" || public.NumberPhone != "" || public.VehicleNote != nil {
		t.Fatalf("wrong public projection: %+v", public)
	}
	publicBody := send(&other, "GET", publicPath, "", 200).Body.String()
	for _, private := range []string{"vehicleNote", "63AD-11699", "owner@example.test", "0901234567", "original-hash", "sessionVersion"} {
		if strings.Contains(publicBody, private) {
			t.Fatalf("public profile leaked %q", private)
		}
	}
	send(&owner, "PATCH", path, `{"bio":"Changed bio"}`, 204)
	got = read(&owner, path)
	if got.Bio != "Changed bio" || got.DisplayName != "Nguyễn Tấn Đạt" || got.VehicleNote == nil || *got.VehicleNote != "63AD-11699" {
		t.Fatalf("omitted fields overwritten: %+v", got)
	}
	for _, invalid := range []string{`{}`, `null`, `{"bio":123}`, `{"bio":"valid","displayName":false}`, `{"username":"hijack"}`, `{"email":"hijack@example.test"}`, `{"password":"changed"}`, `{"sessionVersion":50}`, `{"avatarUrl":"https://example.test"}`, `{"userId":"` + other.ID.String() + `","bio":"changed"}`, `{"bio":"first"}{"bio":"second"}`, `{"bio":"` + strings.Repeat("x", 501) + `"}`} {
		send(&owner, "PATCH", path, invalid, 400)
	}
	send(&owner, "PATCH", path, `{"bio":"`+strings.Repeat("x", 40*1024)+`"}`, 413)
	send(nil, "PATCH", path, `{"bio":"changed"}`, 401)
	unchanged := read(&owner, path)
	if unchanged.Bio != "Changed bio" {
		t.Fatal("invalid request partially wrote profile")
	}
	otherProfile := read(&other, path)
	if otherProfile.Bio != "" || otherProfile.DisplayName != other.Username {
		t.Fatal("profile update modified another user")
	}
	send(&owner, "PATCH", path, `{"displayName":null,"bio":null,"vehicleName":"","vehicleNote":null}`, 204)
	cleared := read(&owner, path)
	if cleared.DisplayName != owner.Username || cleared.Bio != "" || cleared.VehicleName != "" || cleared.VehicleNote == nil || *cleared.VehicleNote != "" {
		t.Fatalf("cannot clear fields: %+v", cleared)
	}
	var saved model.User
	if err := db.First(&saved, "id=?", owner.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Username != owner.Username || saved.Email != owner.Email || saved.Password != owner.Password || saved.SessionVersion != owner.SessionVersion || saved.NumberPhone != owner.NumberPhone {
		t.Fatal("profile update changed identity or credentials")
	}
	send(&owner, "GET", "/v1/auth/user/"+uuid.NewString(), "", 404)
	if err := db.Where("follower_id=? AND following_id=?", other.ID, owner.ID).Delete(&followModel.UserFollow{}).Error; err != nil {
		t.Fatal(err)
	}
	afterUnfollow := read(&other, publicPath)
	if afterUnfollow.FollowerCount != 0 || afterUnfollow.FollowingCount != 1 || afterUnfollow.ViewerIsFollowing {
		t.Fatalf("profile retained old follow state: %+v", afterUnfollow)
	}
}
