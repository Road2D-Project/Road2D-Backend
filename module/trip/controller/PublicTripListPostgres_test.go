package controller

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
)

func TestPublicTripListSharesSortingButNeverPersonalVisibility(t *testing.T) {
	f := newTripMembershipFixture(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	a, b, c := f.trip(t, true, 4), f.trip(t, true, 4), f.trip(t, true, 4)
	private, closed, full := f.trip(t, false, 4), f.trip(t, true, 4), f.trip(t, true, 2)
	if err := f.db.Model(&model.Trip{}).Where("id=?", closed.ID).Update("status", enum.TripActive).Error; err != nil {
		t.Fatal(err)
	}
	as, ae, bs, be := now.Add(24*time.Hour), now.Add(25*time.Hour), now.Add(-time.Hour), now.Add(time.Hour)
	for i, trip := range []model.Trip{a, b, c} {
		values := map[string]any{"created_at": now.Add(time.Duration(i-5) * time.Hour), "updated_at": now.Add(time.Duration(-i) * time.Hour)}
		if i == 0 {
			values["start_time"], values["end_time"] = as, ae
		}
		if i == 1 {
			values["start_time"], values["end_time"] = bs, be
		}
		if err := f.db.Model(&model.Trip{}).Where("id=?", trip.ID).Updates(values).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Disallowed rows sort first unless discovery constraints are applied before LIMIT.
	for _, trip := range []model.Trip{private, closed, full} {
		if err := f.db.Model(&model.Trip{}).Where("id=?", trip.ID).Updates(map[string]any{"start_time": now.Add(-72 * time.Hour), "updated_at": now.Add(time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	setPersonalHidden(t, f, 1, a.ID.String(), `{"hidden":true}`, 200)
	for _, tc := range []struct {
		query string
		order []model.Trip
	}{
		{"", []model.Trip{a, b, c}},
		{"?sortBy=startTime&sortOrder=asc", []model.Trip{b, a, c}},
		{"?sortBy=startTime&sortOrder=desc", []model.Trip{a, b, c}},
		{"?sortBy=endTime&sortOrder=asc", []model.Trip{b, a, c}},
		{"?sortBy=endTime&sortOrder=desc", []model.Trip{a, b, c}},
		{"?sortBy=createdTime&sortOrder=asc", []model.Trip{a, b, c}},
		{"?sortBy=updatedTime&sortOrder=asc", []model.Trip{c, b, a}},
	} {
		w := f.send(t, 1, "GET", "/public"+tc.query, 200)
		if strings.Contains(w.Body.String(), `"hidden"`) || strings.Contains(w.Body.String(), `"myRole"`) {
			t.Fatalf("personal state leaked into public list: %s", w.Body.String())
		}
		var out response.TripListResponse
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Trips) != len(tc.order) {
			t.Fatalf("%s returned %d trips", tc.query, len(out.Trips))
		}
		for i, trip := range tc.order {
			if out.Trips[i].ID != trip.ID {
				t.Fatalf("%s: wrong sort or discovery filtering", tc.query)
			}
		}
	}
	rows, err := repository.NewTripRepository(f.db).ListTrips(t.Context(), model.TripListQuery{Scope: model.PublicTripsScope, SortBy: "startTime", SortOrder: "asc", Limit: 1})
	if err != nil || len(rows) != 1 || rows[0].Trip.ID != b.ID {
		t.Fatalf("discovery filtered after limit: %v", err)
	}
	if hidden := myTrips(t, f, 1, "?hidden=only"); len(hidden) != 1 || hidden[0].ID != a.ID || !hidden[0].Hidden {
		t.Fatal("public listing changed personal hiding")
	}
	for _, query := range []string{
		"?hidden=exclude", "?hidden=only", "?hidden=include", "?hidden=",
		"?scope=mine", "?userId=another-user", "?visibility=false", "?status=active", "?limit=5000",
		"?sortBy=missing", "?sortOrder=sideways", "?sortOrder=asc&sortOrder=desc", "?sortBy=startTime&sortBy=endTime",
	} {
		f.send(t, 1, "GET", "/public"+query, 400)
	}
}
