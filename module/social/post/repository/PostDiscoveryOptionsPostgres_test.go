package repository_test

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	response "Road-To-Destination-BE/module/social/post/model/response"
	rating "Road-To-Destination-BE/module/social/rating/model"
	trip "Road-To-Destination-BE/module/trip/model"
	"github.com/google/uuid"
)

func TestDiscoverySortFiltersAndCursor(t *testing.T) {
	f := newPublishingFixture(t)
	first, second, hidden := f.trip(t), f.trip(t), f.trip(t)
	start := time.Now().UTC()
	for i, item := range []trip.Trip{first, second, hidden} {
		end := start.Add(time.Duration(i+1) * 24 * time.Hour)
		if err := f.db.Model(&trip.Trip{}).Where("id=?", item.ID).Updates(map[string]any{"start_time": start, "end_time": end, "total_distance": 9999}).Error; err != nil {
			t.Fatal(err)
		}
		if err := f.db.Model(&trip.Travel{}).Where("trip_id=?", item.ID).Update("distance_m", float64((i+1)*10)).Error; err != nil {
			t.Fatal(err)
		}
	}
	post1 := f.create(t, map[string]any{"type": "trip", "tripId": first.ID, "tripDisplayFields": []string{"totalDistance", "startTime", "endTime"}})
	post2 := f.create(t, map[string]any{"type": "trip", "tripId": second.ID, "tripDisplayFields": []string{"totalDistance", "startTime", "endTime"}})
	post3 := f.create(t, map[string]any{"type": "trip", "tripId": hidden.ID, "tripDisplayFields": []string{}})
	for _, row := range []rating.PostRating{{PostID: post1.ID, UserID: f.users[1].ID, Score: 5}, {PostID: post2.ID, UserID: f.users[1].ID, Score: 2}} {
		if err := f.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, endpoint := range []string{"/posts?type=trip", "/feed?mode=explore&type=trip"} {
		read := func(path string) response.PostListResponse {
			t.Helper()
			w := f.send(t, 2, "GET", path, "", 200)
			var p response.PostListResponse
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			return p
		}
		for _, test := range []struct {
			query string
			ids   []uuid.UUID
		}{
			{"&sortBy=distance&sortOrder=desc", []uuid.UUID{post2.ID, post1.ID, post3.ID}},
			{"&sortBy=distance&sortOrder=asc", []uuid.UUID{post1.ID, post2.ID, post3.ID}},
			{"&sortBy=rating&sortOrder=desc", []uuid.UUID{post1.ID, post2.ID, post3.ID}},
			{"&minDistanceM=30&maxDistanceM=50", []uuid.UUID{post2.ID}},
			{"&minDays=2&maxDays=2", []uuid.UUID{post2.ID}},
		} {
			path := endpoint + test.query + "&limit=1"
			var got []uuid.UUID
			for {
				page := read(path)
				for _, item := range page.Items {
					got = append(got, item.ID)
				}
				if !page.HasMore {
					break
				}
				if page.NextCursor == "" {
					t.Fatal("missing cursor")
				}
				path = endpoint + test.query + "&limit=1&cursor=" + url.QueryEscape(page.NextCursor)
				if len(got) > 5 {
					t.Fatal("cursor loop")
				}
			}
			if len(got) != len(test.ids) {
				t.Fatalf("%s%s: got %v want %v", endpoint, test.query, got, test.ids)
			}
			for i := range got {
				if got[i] != test.ids[i] {
					t.Fatalf("%s%s: got %v want %v", endpoint, test.query, got, test.ids)
				}
			}
		}
		page := read(endpoint + "&sortBy=distance&limit=1")
		f.send(t, 2, "GET", endpoint+"&sortBy=rating&limit=1&cursor="+url.QueryEscape(page.NextCursor), "", 400)
		f.send(t, 2, "GET", endpoint+"&minDistanceM=bad", "", 400)
	}
}
