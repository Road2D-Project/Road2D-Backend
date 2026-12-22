package controller

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func setPersonalHidden(t *testing.T, f *tripMembershipFixture, actor int, tripID, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("PATCH", "/v1/trips/"+tripID+"/preferences", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if actor >= 0 {
		req.Header.Set("Authorization", "Bearer "+f.tokens[actor])
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("PATCH preferences %s: %d want %d: %s", body, w.Code, want, w.Body.String())
	}
	return w
}

func myTrips(t *testing.T, f *tripMembershipFixture, actor int, query string) []response.MyTripResponse {
	t.Helper()
	w := f.send(t, actor, "GET", query, 200)
	var list response.MyTripListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Trips == nil {
		t.Fatal("empty My Trips must be [] rather than null")
	}
	return list.Trips
}

func TestMyTripsHiddenIsPersonalAndDoesNotRevokeMembership(t *testing.T) {
	f := newTripMembershipFixture(t)
	a, b := f.trip(t, false, 5), f.trip(t, false, 5)
	var beforeShared model.Trip
	if err := f.db.First(&beforeShared, "id=?", a.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := myTrips(t, f, 1, ""); len(got) != 2 {
		t.Fatalf("initial trips=%d", len(got))
	}
	for range 2 {
		setPersonalHidden(t, f, 1, a.ID.String(), `{"hidden":true}`, 200)
	}
	visible := myTrips(t, f, 1, "")
	if len(visible) != 1 || visible[0].ID != b.ID || visible[0].Hidden {
		t.Fatal("hidden trip remained in default list")
	}
	hidden := myTrips(t, f, 1, "?hidden=only")
	if len(hidden) != 1 || hidden[0].ID != a.ID || !hidden[0].Hidden {
		t.Fatal("hidden-only filter failed")
	}
	if got := myTrips(t, f, 1, "?hidden=include"); len(got) != 2 {
		t.Fatal("include filter lost a trip")
	}
	if got := myTrips(t, f, 0, ""); len(got) != 2 {
		t.Fatal("hiding changed another member's list")
	}
	detail := f.send(t, 1, "GET", "/"+a.ID.String(), 200)
	var viewer response.TripViewerResponse
	if err := json.Unmarshal(detail.Body.Bytes(), &viewer); err != nil {
		t.Fatal(err)
	}
	if viewer.Hidden == nil || !*viewer.Hidden {
		t.Fatal("trip detail lost personal hidden preference")
	}
	f.send(t, 1, "GET", "/"+a.ID.String()+"/members", 200)
	var seat model.TripMember
	if err := f.db.First(&seat, "trip_id=? AND user_id=?", a.ID, f.users[1].ID).Error; err != nil {
		t.Fatal(err)
	}
	if seat.Status != enum.MembershipActive || seat.Role != enum.TripRoleMember || !seat.Hidden {
		t.Fatal("hiding altered membership or role")
	}
	var stored model.Trip
	if err := f.db.First(&stored, "id=?", a.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Visibility != a.Visibility || stored.Status != a.Status || !stored.UpdatedAt.Equal(beforeShared.UpdatedAt) {
		t.Fatal("personal preference modified shared trip")
	}
	// Migration is repeatable and must preserve the personal preference.
	if err := configuration.AutoMigrate(f.db); err != nil {
		t.Fatal(err)
	}
	if got := myTrips(t, f, 1, "?hidden=only"); len(got) != 1 {
		t.Fatal("migration reset hidden preference")
	}
	setPersonalHidden(t, f, 1, a.ID.String(), `{"hidden":false}`, 200)
	if got := myTrips(t, f, 1, ""); len(got) != 2 {
		t.Fatal("explicit false did not unhide")
	}
	if got := myTrips(t, f, 1, "?hidden=only"); len(got) != 0 {
		t.Fatal("unhidden trip remained hidden")
	}
}

func TestMyTripsPreferencesRejectInvalidBodiesAndInactiveActors(t *testing.T) {
	f := newTripMembershipFixture(t)
	trip := f.trip(t, true, 6)
	f.membership(t, trip.ID, 2, enum.TripRoleMember, enum.MembershipInvited)
	f.membership(t, trip.ID, 3, enum.TripRoleMember, enum.MembershipLeft)
	for _, actor := range []int{2, 3, 4} {
		setPersonalHidden(t, f, actor, trip.ID.String(), `{"hidden":true}`, 403)
	}
	setPersonalHidden(t, f, -1, trip.ID.String(), `{"hidden":true}`, 401)
	setPersonalHidden(t, f, 1, "invalid-id", `{"hidden":true}`, 400)
	setPersonalHidden(t, f, 1, uuid.NewString(), `{"hidden":true}`, 403)
	for _, body := range []string{`{}`, `null`, `{"hidden":null}`, `{"hidden":"true"}`, `{"hidden":1}`, `{"hidden":true,"userId":"other"}`, `{"hidden":true} {"hidden":false}`} {
		setPersonalHidden(t, f, 1, trip.ID.String(), body, 400)
	}
	for _, query := range []string{"?hidden=true", "?hidden=exclude&hidden=only", "?sortOrder=sideways", "?sortBy=missing", "?sortBy=" + url.QueryEscape("start_time; DROP TABLE trips"), "?sortOrder=asc&sortOrder=desc", "?sortBy=startTime&sortBy=endTime"} {
		f.send(t, 1, "GET", query, 400)
	}
	if got := myTrips(t, f, 1, ""); len(got) != 1 || got[0].Hidden {
		t.Fatal("invalid preference request changed the trip")
	}
}

func TestMyTripsSortsTimesWithNullsLastAndReturnsServerPhase(t *testing.T) {
	f := newTripMembershipFixture(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	a, b, c, d := f.trip(t, false, 5), f.trip(t, false, 5), f.trip(t, false, 5), f.trip(t, false, 5)
	trips := []model.Trip{a, b, c, d}
	starts := []*time.Time{nil, nil, nil, nil}
	ends := []*time.Time{nil, nil, nil, nil}
	as, ae, bs, be, ds, de := now.Add(24*time.Hour), now.Add(25*time.Hour), now.Add(-time.Hour), now.Add(time.Hour), now.Add(-48*time.Hour), now.Add(-24*time.Hour)
	starts[0], ends[0], starts[1], ends[1], starts[3], ends[3] = &as, &ae, &bs, &be, &ds, &de
	for i, trip := range trips {
		if err := f.db.Model(&model.Trip{}).Where("id=?", trip.ID).Updates(map[string]any{"start_time": starts[i], "end_time": ends[i], "created_at": now.Add(time.Duration(i-5) * time.Hour), "updated_at": now.Add(time.Duration(-i) * time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		query string
		order []int
	}{
		{"", []int{0, 1, 2, 3}},
		{"?sortBy=startTime&sortOrder=asc", []int{3, 1, 0, 2}},
		{"?sortBy=startTime&sortOrder=desc", []int{0, 1, 3, 2}},
		{"?sortBy=endTime&sortOrder=asc", []int{3, 1, 0, 2}},
		{"?sortBy=endTime&sortOrder=desc", []int{0, 1, 3, 2}},
		{"?sortBy=createdTime&sortOrder=asc", []int{0, 1, 2, 3}},
		{"?sortBy=updatedTime&sortOrder=asc", []int{3, 2, 1, 0}},
	} {
		got := myTrips(t, f, 1, tc.query)
		if len(got) != len(tc.order) {
			t.Fatalf("%s: trips=%d", tc.query, len(got))
		}
		for i, index := range tc.order {
			if got[i].ID != trips[index].ID {
				t.Fatalf("%s: wrong order at %d", tc.query, i)
			}
		}
	}
	got := myTrips(t, f, 1, "")
	for i, want := range []*response.TripTimePhase{phasePointer(response.TripUpcoming), phasePointer(response.TripOngoing), nil, phasePointer(response.TripPast)} {
		if want == nil {
			if got[i].TimePhase != nil {
				t.Fatal("missing schedule classified")
			}
			continue
		}
		if got[i].TimePhase == nil || *got[i].TimePhase != *want {
			t.Fatalf("trip %d has wrong server phase", i)
		}
	}
	// Hidden filtering composes with sorting and does not affect the owner's list.
	setPersonalHidden(t, f, 1, b.ID.String(), `{"hidden":true}`, 200)
	only := myTrips(t, f, 1, "?hidden=only&sortBy=startTime&sortOrder=asc")
	if len(only) != 1 || only[0].ID != b.ID {
		t.Fatal("combined hidden/time query failed")
	}
}

func phasePointer(phase response.TripTimePhase) *response.TripTimePhase { return &phase }
