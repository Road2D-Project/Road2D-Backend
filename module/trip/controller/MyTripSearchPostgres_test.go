package controller

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/utils/enum"
)

func TestMyTripsSearchFiltersAndCursorBeforeLimit(t *testing.T) {
	f := newTripMembershipFixture(t)
	a, b, c, noise := f.trip(t, false, 5), f.trip(t, false, 5), f.trip(t, false, 5), f.trip(t, false, 5)
	searchBranch(t, f, a.ID, false, nil, "TP.HCM", "Gò Công")
	searchBranch(t, f, b.ID, false, nil, "Gò Công", "Mỹ Tho")
	searchBranch(t, f, noise.ID, false, nil, "TP.HCM", "Gò Công", "Mỹ Tho")
	if err := f.db.Model(&model.Trip{}).Where("id=?", c.ID).Updates(map[string]any{"name": "Một ngày ở Gò Công", "status": enum.TripCompleted}).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i, trip := range []model.Trip{a, b, c, noise} {
		start, end := now.Add(time.Duration(i+1)*time.Hour), now.Add(time.Duration(i+2)*time.Hour)
		if err := f.db.Model(&model.Trip{}).Where("id=?", trip.ID).Updates(map[string]any{"start_time": start, "end_time": end, "updated_at": now.Add(time.Duration(i) * time.Minute)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	read := func(actor int, query string) response.MyTripListResponse {
		t.Helper()
		var out response.MyTripListResponse
		if err := json.Unmarshal(f.send(t, actor, "GET", query, 200).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	query := "?q=" + url.QueryEscape("  GO  CONG ") + "&sortBy=updatedTime&sortOrder=asc&limit=1"
	seen := map[string]bool{}
	cursor := ""
	for i := 0; i < 3; i++ {
		path := query
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		page := read(1, path)
		if len(page.Trips) != 1 || page.HasMore == nil {
			t.Fatalf("page %d = %+v", i, page)
		}
		id := page.Trips[0].ID.String()
		if seen[id] {
			t.Fatal("cursor duplicated result")
		}
		seen[id] = true
		if i < 2 && !*page.HasMore {
			t.Fatal("missing next page")
		}
		cursor = page.NextCursor
	}
	if !seen[a.ID.String()] || !seen[b.ID.String()] || !seen[c.ID.String()] || seen[noise.ID.String()] || cursor != "" {
		t.Fatalf("search matches: %v", seen)
	}
	completed := read(1, "?q=Go%20Cong&status=completed&timePhase=upcoming")
	if len(completed.Trips) != 1 || completed.Trips[0].ID != c.ID {
		t.Fatalf("status/phase: %+v", completed)
	}
	if items := read(4, "?q=Go%20Cong").Trips; len(items) != 0 {
		t.Fatal("search exposed another user's private trips")
	}
	first := read(1, query)
	f.send(t, 0, "GET", query+"&cursor="+url.QueryEscape(first.NextCursor), 400)
	f.send(t, 1, "GET", "?status=unknown", 400)
	f.send(t, 1, "GET", "?timePhase=unknown", 400)
	f.send(t, 1, "GET", "?limit=0", 400)
	f.send(t, 1, "GET", "?limit=101", 400)
	f.send(t, 1, "GET", "?cursor=invalid", 400)
}

func TestMyTripsCursorPreservesNullsLastForBothDirections(t *testing.T) {
	f := newTripMembershipFixture(t)
	trips := []model.Trip{f.trip(t, false, 5), f.trip(t, false, 5), f.trip(t, false, 5), f.trip(t, false, 5)}
	at := time.Now().UTC().Truncate(time.Microsecond)
	for i, trip := range trips {
		var start *time.Time
		if i < 2 {
			value := at
			start = &value
		}
		if err := f.db.Model(&model.Trip{}).Where("id = ?", trip.ID).Update("start_time", start).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, direction := range []string{"asc", "desc"} {
		seen := map[string]bool{}
		cursor := ""
		for pageNo := 0; pageNo < 4; pageNo++ {
			path := "?sortBy=startTime&sortOrder=" + direction + "&limit=1"
			if cursor != "" {
				path += "&cursor=" + url.QueryEscape(cursor)
			}
			var page response.MyTripListResponse
			if err := json.Unmarshal(f.send(t, 1, "GET", path, 200).Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if len(page.Trips) != 1 {
				t.Fatalf("%s page %d size %d", direction, pageNo, len(page.Trips))
			}
			row := page.Trips[0]
			if seen[row.ID.String()] || (pageNo < 2 && row.StartTime == nil) || (pageNo >= 2 && row.StartTime != nil) {
				t.Fatalf("%s page %d invalid order/duplicate", direction, pageNo)
			}
			seen[row.ID.String()] = true
			cursor = page.NextCursor
		}
		if cursor != "" || len(seen) != 4 {
			t.Fatal("paging did not finish")
		}
	}
}
