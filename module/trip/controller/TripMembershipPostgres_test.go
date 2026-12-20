package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/share/outbox"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type tripMembershipFixture struct {
	db     *gorm.DB
	router *gin.Engine
	users  []authModel.User
	tokens []string
}

func newTripMembershipFixture(t *testing.T) *tripMembershipFixture {
	t.Helper()
	t.Setenv("SECRET_JWT", "trip-admission-test-secret-01234567890123456789")
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	f := &tripMembershipFixture{db: db, router: gin.New()}
	for i := range 6 {
		user := authModel.User{Username: fmt.Sprintf("rider%d", i), Email: fmt.Sprintf("rider%d@example.test", i), Password: "private-hash", SessionVersion: 1}
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		token, err := authService.CreateToken(&user)
		if err != nil {
			t.Fatal(err)
		}
		f.users = append(f.users, user)
		f.tokens = append(f.tokens, token)
	}
	auth := middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(db))
	ctrl := &TripController{db: db, auth: auth}
	trips := f.router.Group("/v1/trips", auth.RequireAuth())
	ctrl.registerTripRoutes(trips)
	ctrl.registerMemberRoutes(trips)
	return f
}

func (f *tripMembershipFixture) trip(t *testing.T, public bool, limit int) model.Trip {
	t.Helper()
	trip := model.Trip{OwnerID: f.users[0].ID, Name: "Admission", Status: enum.TripPlanning, TripType: enum.TripTypeBronze,
		MemberLimit: limit, Visibility: public, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: strings.Repeat("a", 64)}
	now := time.Now().UTC()
	var roster []model.TripMember
	for i, role := range []enum.TripRole{enum.TripRoleLeader, enum.TripRoleMember} {
		roster = append(roster, model.TripMember{UserID: f.users[i].ID, Role: role, Status: enum.MembershipActive, Nickname: f.users[i].Username, JoinedAt: &now})
	}
	if err := repository.NewTripRepository(f.db).CreateTripWithMembers(t.Context(), &trip, roster, nil); err != nil {
		t.Fatal(err)
	}
	return trip
}

func (f *tripMembershipFixture) membership(t *testing.T, tripID uuid.UUID, user int, role enum.TripRole, status enum.MembershipStatus) model.TripMember {
	t.Helper()
	now := time.Now().UTC()
	member := model.TripMember{TripID: tripID, UserID: f.users[user].ID, Role: role, Status: status, Nickname: f.users[user].Username}
	if status.IsActive() {
		member.JoinedAt = &now
	}
	if err := f.db.Create(&member).Error; err != nil {
		t.Fatal(err)
	}
	return member
}

func (f *tripMembershipFixture) request(ctx context.Context, actor int, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/v1/trips"+path, nil).WithContext(ctx)
	if actor >= 0 {
		req.Header.Set("Authorization", "Bearer "+f.tokens[actor])
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}

func (f *tripMembershipFixture) send(t *testing.T, actor int, method, path string, want int) *httptest.ResponseRecorder {
	t.Helper()
	w := f.request(t.Context(), actor, method, path)
	if w.Code != want {
		t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}

func (f *tripMembershipFixture) assertMember(t *testing.T, w *httptest.ResponseRecorder, want enum.MembershipStatus) {
	t.Helper()
	var got response.TripMemberResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != want || (want.IsActive() != (got.JoinedAt != nil)) {
		t.Fatalf("wrong status/joinedAt: %+v", got)
	}
	for _, secret := range []string{"private-hash", "@example.test", "inviteToken"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("membership leaked %q", secret)
		}
	}
}

func TestTripAdmissionHTTPPublicRequestsAndMemberInvitesRequireConsent(t *testing.T) {
	f := newTripMembershipFixture(t)
	trip := f.trip(t, true, 4)
	base := "/" + trip.ID.String()
	f.assertDetail(t, 2, trip, nil, true, 2)
	f.send(t, -1, "POST", base+"/join", 401)
	f.send(t, 2, "POST", "/invalid/join", 400)
	f.send(t, 2, "POST", "/"+uuid.NewString()+"/join", 404)
	f.assertMember(t, f.send(t, 2, "POST", base+"/join", 200), enum.MembershipPending)
	pending := enum.MembershipPending
	f.assertDetail(t, 2, trip, &pending, false, 2)
	f.send(t, 2, "POST", base+"/join", 409)
	f.send(t, 2, "GET", base+"/members", 403)
	approval := base + "/join-requests/" + f.users[2].ID.String() + "?action=accept"
	f.send(t, 1, "POST", approval, 403)
	f.assertMember(t, f.send(t, 0, "POST", approval, 200), enum.MembershipActive)
	active := enum.MembershipActive
	f.assertDetail(t, 2, trip, &active, false, 3)
	f.send(t, 2, "GET", base+"/members", 200)

	invite := base + "/invite/" + f.users[3].ID.String()
	f.assertMember(t, f.send(t, 1, "POST", invite, 200), enum.MembershipPending)
	f.assertMember(t, f.send(t, 0, "POST", base+"/join-requests/"+f.users[3].ID.String()+"?action=accept", 200), enum.MembershipInvited)
	f.send(t, 3, "GET", base+"/members", 403)
	w := f.send(t, 3, "GET", "/invitations", 200)
	if !strings.Contains(w.Body.String(), trip.ID.String()) {
		t.Fatal("approved suggestion was not delivered as an invitation")
	}
	f.assertMember(t, f.send(t, 3, "POST", base+"/invitations?action=accept", 200), enum.MembershipActive)
	f.send(t, 3, "POST", base+"/invitations?action=accept", 409)
	f.send(t, 4, "POST", base+"/join", 409)
	f.assertDetail(t, 4, trip, nil, false, 4)
	f.send(t, 0, "POST", base+"/invite/"+f.users[4].ID.String(), 409)
	f.send(t, 2, "POST", base+"/join", 409)
}

func (f *tripMembershipFixture) assertDetail(t *testing.T, actor int, trip model.Trip, want *enum.MembershipStatus, canJoin bool, active int) {
	t.Helper()
	w := f.send(t, actor, "GET", "/"+trip.ID.String(), 200)
	var got response.TripViewerResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.CanRequestJoin != canJoin || got.ActiveMemberCount != active || (got.MyMembershipStatus == nil) != (want == nil) || (want != nil && got.MyMembershipStatus != nil && *want != *got.MyMembershipStatus) {
		t.Fatalf("wrong viewer state: %s", w.Body.String())
	}
	if (got.MyRole != nil) != (want != nil && want.IsActive()) {
		t.Fatalf("non-active user was given a role: %s", w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(w.Body.String(), trip.InviteToken) {
		t.Fatal("trip detail was cacheable or exposed its invite token")
	}
}

func TestTripAdmissionHTTPPrivateLinksAndRejectedRowsCanRejoin(t *testing.T) {
	f := newTripMembershipFixture(t)
	trip := f.trip(t, false, 5)
	base := "/" + trip.ID.String()
	f.send(t, 2, "GET", base, 404)
	f.send(t, 2, "POST", base+"/join", 404)
	f.assertMember(t, f.send(t, 2, "POST", "/join/"+trip.InviteToken, 200), enum.MembershipPending)
	f.assertMember(t, f.send(t, 0, "POST", base+"/join-requests/"+f.users[2].ID.String()+"?action=reject", 200), enum.MembershipRejected)
	f.assertMember(t, f.send(t, 0, "POST", base+"/invite/"+f.users[2].ID.String(), 200), enum.MembershipInvited)
	f.assertMember(t, f.send(t, 2, "POST", base+"/invitations?action=reject", 200), enum.MembershipRejected)
	f.assertMember(t, f.send(t, 2, "POST", "/join/"+trip.InviteToken, 200), enum.MembershipPending)
	f.assertMember(t, f.send(t, 0, "POST", base+"/join-requests/"+f.users[2].ID.String()+"?action=accept", 200), enum.MembershipActive)
	f.send(t, 2, "GET", base, 200)
	var rows int64
	if err := f.db.Model(&model.TripMember{}).Where("trip_id=? AND user_id=?", trip.ID, f.users[2].ID).Count(&rows).Error; err != nil || rows != 1 {
		t.Fatalf("rejoin duplicated membership: rows=%d err=%v", rows, err)
	}
}

func TestTripAdmissionHTTPDiscoveryAndClosedStatuses(t *testing.T) {
	f := newTripMembershipFixture(t)
	open := f.trip(t, true, 3)
	f.trip(t, false, 3)
	f.trip(t, true, 2)
	for _, status := range []enum.TripStatus{enum.TripLocked, enum.TripActive, enum.TripStay, enum.TripCompleted} {
		t.Run(status.String(), func(t *testing.T) {
			trip := f.trip(t, true, 5)
			f.membership(t, trip.ID, 2, enum.TripRoleMember, enum.MembershipPending)
			f.membership(t, trip.ID, 3, enum.TripRoleMember, enum.MembershipInvited)
			if err := f.db.Model(&trip).Update("status", status).Error; err != nil {
				t.Fatal(err)
			}
			base := "/" + trip.ID.String()
			f.assertDetail(t, 4, trip, nil, false, 2) // Closed public trips remain readable.
			f.send(t, 4, "POST", base+"/join", 409)
			f.send(t, 4, "POST", "/join/"+trip.InviteToken, 409)
			f.send(t, 0, "POST", base+"/invite/"+f.users[4].ID.String(), 409)
			f.send(t, 0, "POST", base+"/join-requests/"+f.users[2].ID.String()+"?action=accept", 409)
			f.send(t, 3, "POST", base+"/invitations?action=accept", 409)
		})
	}
	w := f.send(t, 4, "GET", "/public", 200)
	var list response.TripListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Trips) != 1 || list.Trips[0].ID != open.ID || strings.Contains(w.Body.String(), open.InviteToken) {
		t.Fatalf("discovery returned unavailable trips or an invite token: %s", w.Body.String())
	}
}

// Hold the parent lock until both HTTP operations are waiting on it. This makes
// the last-seat race deterministic instead of relying on goroutine timing.
func (f *tripMembershipFixture) blockedRequests(t *testing.T, trip model.Trip, actors []int, paths []string, beforeUnlock func(*gorm.DB)) []*httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	blocker := f.db.WithContext(ctx).Begin()
	defer blocker.Rollback()
	var id string
	if err := blocker.Raw("SELECT id FROM trips WHERE id=? FOR UPDATE", trip.ID).Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	var blockerPID int
	if err := blocker.Raw("SELECT pg_backend_pid()").Scan(&blockerPID).Error; err != nil {
		t.Fatal(err)
	}
	results := make(chan *httptest.ResponseRecorder, len(paths))
	for i, path := range paths {
		go func(actor int, path string) { results <- f.request(ctx, actor, "POST", path) }(actors[i], path)
	}
	deadline := time.Now().Add(5 * time.Second)
	var waiting int
	for time.Now().Before(deadline) {
		if err := f.db.WithContext(ctx).Raw(`WITH RECURSIVE blocked AS (
			SELECT pid FROM pg_stat_activity WHERE ? = ANY(pg_blocking_pids(pid))
			UNION
			SELECT a.pid FROM pg_stat_activity a JOIN blocked b ON b.pid = ANY(pg_blocking_pids(a.pid))
		) SELECT COUNT(*) FROM blocked`, blockerPID).Scan(&waiting).Error; err != nil {
			blocker.Rollback()
			t.Fatal(err)
		}
		if waiting >= len(paths) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if beforeUnlock != nil {
		beforeUnlock(blocker)
	}
	if err := blocker.Commit().Error; err != nil {
		t.Fatal(err)
	}
	responses := make([]*httptest.ResponseRecorder, 0, len(paths))
	for range paths {
		select {
		case w := <-results:
			responses = append(responses, w)
		case <-ctx.Done():
			t.Fatal("membership request did not finish")
		}
	}
	if waiting < len(paths) {
		t.Fatalf("operations did not reach the trip lock: %d waiting, want %d", waiting, len(paths))
	}
	return responses
}

func TestTripAdmissionHTTPConcurrentAcceptsCannotTakeTheSameLastSeat(t *testing.T) {
	f := newTripMembershipFixture(t)
	for _, duplicate := range []bool{false, true} {
		t.Run(fmt.Sprintf("sameApplicant=%t", duplicate), func(t *testing.T) {
			trip := f.trip(t, true, 3)
			f.membership(t, trip.ID, 2, enum.TripRoleMember, enum.MembershipPending)
			f.membership(t, trip.ID, 3, enum.TripRoleMember, enum.MembershipInvited)
			base := "/" + trip.ID.String()
			paths := []string{base + "/join-requests/" + f.users[2].ID.String() + "?action=accept", base + "/invitations?action=accept"}
			actors := []int{0, 3}
			if duplicate {
				paths[1], actors[1] = paths[0], 0
			}
			responses := f.blockedRequests(t, trip, actors, paths, nil)
			codes := []int{responses[0].Code, responses[1].Code}
			sort.Ints(codes)
			if codes[0] != 200 || codes[1] != 409 {
				t.Fatalf("expected one acceptance and one conflict: %v; %s; %s", codes, responses[0].Body.String(), responses[1].Body.String())
			}
			var active int64
			if err := f.db.Model(&model.TripMember{}).Where("trip_id=? AND status='active'", trip.ID).Count(&active).Error; err != nil || active != 3 {
				t.Fatalf("last seat was oversubscribed: active=%d err=%v", active, err)
			}
		})
	}
}

func TestTripAdmissionHTTPRechecksTripChangesAfterWaitingForLock(t *testing.T) {
	f := newTripMembershipFixture(t)
	for _, change := range []struct {
		field string
		value any
		want  int
		token bool
	}{{"visibility", false, 404, false}, {"status", enum.TripLocked, 409, false}, {"invite_token", uuid.NewString(), 404, true}} {
		t.Run(change.field, func(t *testing.T) {
			trip := f.trip(t, true, 3)
			path := "/" + trip.ID.String() + "/join"
			if change.token {
				path = "/join/" + trip.InviteToken
			}
			responses := f.blockedRequests(t, trip, []int{2}, []string{path}, func(tx *gorm.DB) {
				if err := tx.Model(&model.Trip{}).Where("id=?", trip.ID).Update(change.field, change.value).Error; err != nil {
					t.Fatal(err)
				}
			})
			if responses[0].Code != change.want {
				t.Fatalf("stale %s used: HTTP %d: %s", change.field, responses[0].Code, responses[0].Body.String())
			}
			var count int64
			if err := f.db.Model(&model.TripMember{}).Where("trip_id=? AND user_id=?", trip.ID, f.users[2].ID).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("failed join wrote membership: count=%d err=%v", count, err)
			}
		})
	}
}

func TestTripAdmissionHTTPApprovalRechecksCurrentStaffRole(t *testing.T) {
	f := newTripMembershipFixture(t)
	trip := f.trip(t, true, 4)
	f.membership(t, trip.ID, 2, enum.TripRoleMember, enum.MembershipPending)
	path := "/" + trip.ID.String() + "/join-requests/" + f.users[2].ID.String() + "?action=accept"
	responses := f.blockedRequests(t, trip, []int{0}, []string{path}, func(tx *gorm.DB) {
		// Simulate a role change after HTTP authorization but before approval.
		if err := tx.Model(&model.TripMember{}).Where("trip_id=? AND user_id=?", trip.ID, f.users[0].ID).Update("role", enum.TripRoleMember).Error; err != nil {
			t.Fatal(err)
		}
	})
	if responses[0].Code != 403 {
		t.Fatalf("stale staff role approved a member: %d %s", responses[0].Code, responses[0].Body.String())
	}
	var member model.TripMember
	if err := f.db.First(&member, "trip_id=? AND user_id=?", trip.ID, f.users[2].ID).Error; err != nil || !member.Status.IsPending() {
		t.Fatalf("unauthorized approval changed membership: %+v err=%v", member, err)
	}
}

func TestTripAdmissionHTTPOutboxFailureRollsBackTheSeat(t *testing.T) {
	f := newTripMembershipFixture(t)
	trip := f.trip(t, true, 3)
	f.membership(t, trip.ID, 2, enum.TripRoleMember, enum.MembershipPending)
	const callback = "test:trip-admission-outbox-failure"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "outbox_events" {
			tx.AddError(repository.ErrInternalServerError)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Callback().Create().Remove(callback) })
	f.send(t, 0, "POST", "/"+trip.ID.String()+"/join-requests/"+f.users[2].ID.String()+"?action=accept", 500)
	var member model.TripMember
	if err := f.db.First(&member, "trip_id=? AND user_id=?", trip.ID, f.users[2].ID).Error; err != nil || !member.Status.IsPending() || member.JoinedAt != nil {
		t.Fatalf("failed event committed a seat: %+v err=%v", member, err)
	}
	var events int64
	if err := f.db.Model(&outbox.Event{}).Count(&events).Error; err != nil || events != 0 {
		t.Fatalf("failed transaction retained outbox events: %d err=%v", events, err)
	}
}

func TestTripJoinMessageIsVisibleOnlyToReviewingStaff(t *testing.T) {
	f := newTripMembershipFixture(t)
	trip := f.trip(t, true, 4)
	base := "/" + trip.ID.String()
	sendMessage := func(path, body string, want int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/v1/trips"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.tokens[2])
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("join introduction: %d %s", w.Code, w.Body.String())
		}
	}
	sendMessage(base+"/join", `{"message":"  Hello trip leader  "}`, 200)
	w := f.send(t, 0, "GET", base+"/join-requests", 200)
	if !strings.Contains(w.Body.String(), `"message":"Hello trip leader"`) {
		t.Fatal("trip staff did not receive the message")
	}
	f.send(t, 2, "GET", base+"/join-requests", 403)
	f.send(t, 0, "POST", base+"/join-requests/"+f.users[2].ID.String()+"?action=accept", 200)
	roster := f.send(t, 1, "GET", base+"/members", 200)
	if strings.Contains(roster.Body.String(), "Hello trip leader") || strings.Contains(roster.Body.String(), `"message"`) {
		t.Fatal("trip roster leaked private introduction")
	}
	var member model.TripMember
	if err := f.db.First(&member, "trip_id=? AND user_id=?", trip.ID, f.users[2].ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&member).Update("status", enum.MembershipLeft).Error; err != nil {
		t.Fatal(err)
	}
	sendMessage("/join/"+trip.InviteToken, `{"message":"New trip request"}`, 200)
	w = f.send(t, 0, "GET", base+"/join-requests", 200)
	if !strings.Contains(w.Body.String(), "New trip request") || strings.Contains(w.Body.String(), "Hello trip leader") {
		t.Fatal("token rejoin retained the old introduction")
	}
}
