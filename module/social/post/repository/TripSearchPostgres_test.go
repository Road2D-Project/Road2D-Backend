package repository_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	postModel "Road-To-Destination-BE/module/social/post/model"
	postResponse "Road-To-Destination-BE/module/social/post/model/response"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

func setSearchTrip(t *testing.T, f *publishingFixture, trip uuid.UUID, name string, stops ...string) {
	t.Helper()
	if err := f.db.Model(&tripModel.Trip{}).Where("id = ?", trip).Update("name", name).Error; err != nil {
		t.Fatal(err)
	}
	var branch tripModel.TripBranch
	if err := f.db.Where("trip_id = ? AND NOT is_draft", trip).First(&branch).Error; err != nil {
		t.Fatal(err)
	}
	var saved []tripModel.BranchDestination
	if err := f.db.Where("trip_branch_id = ?", branch.ID).Order("order_in_branch").Find(&saved).Error; err != nil {
		t.Fatal(err)
	}
	for i, name := range stops {
		if err := f.db.Model(&tripModel.Destination{}).Where("id = ?", saved[i].DestinationID).Update("name", name).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestTripPhraseSearchAcrossPostsAndExplorePreservesVisibilityAndCursorScope(t *testing.T) {
	f := newPublishingFixture(t)
	var trips []tripModel.Trip
	for range 9 {
		trips = append(trips, f.trip(t))
	}
	setSearchTrip(t, f, trips[0].ID, "Chuyến đi cuối tuần", "TP.HCM", "Mỹ Tho", "Gò Công")
	setSearchTrip(t, f, trips[1].ID, "Khám phá miền Tây", "Gò Công", "Điểm nghỉ", "Mỹ Tho")
	setSearchTrip(t, f, trips[2].ID, "Một ngày ở Gò Công", "TP.HCM", "Điểm nghỉ", "Mỹ Tho")
	setSearchTrip(t, f, trips[3].ID, "Không có tên cần tìm", "TP.HCM", "Gò Công", "Mỹ Tho")
	setSearchTrip(t, f, trips[4].ID, "Hidden endpoints", "TP.HCM", "Điểm nghỉ", "Gò Công")
	setSearchTrip(t, f, trips[5].ID, "Gò Công riêng tư", "Gò Công", "Điểm nghỉ", "Mỹ Tho")
	setSearchTrip(t, f, trips[6].ID, "Kỷ niệm Gò Công", "TP.HCM", "Điểm nghỉ", "Mỹ Tho")
	setSearchTrip(t, f, trips[7].ID, "Gò", "Công", "Điểm nghỉ", "Mỹ Tho")
	setSearchTrip(t, f, trips[8].ID, "Tuyến 100%_\\ Đà Nẵng", "TP.HCM", "Điểm nghỉ", "Mỹ Tho")
	if err := f.db.Model(&tripModel.Trip{}).Where("id = ?", trips[5].ID).Update("visibility", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&tripModel.Trip{}).Where("id = ?", trips[6].ID).Update("status", enum.TripCompleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&tripModel.Trip{}).Where("id = ?", trips[3].ID).Update("note", "Gò Công").Error; err != nil {
		t.Fatal(err)
	}
	create := func(index int, visible bool) postResponse.PostResponse {
		t.Helper()
		fields := []string{}
		if visible {
			fields = []string{"routeEndpoints"}
		}
		return f.create(t, map[string]any{"type": "trip", "tripId": trips[index].ID, "tripDisplayFields": fields})
	}
	posts := make([]postResponse.PostResponse, len(trips))
	for i := range trips {
		posts[i] = create(i, i != 4)
	}
	// Matching text in post bodies and standalone location tags is out of scope.
	f.create(t, map[string]any{"type": "normal", "body": "Gò Công"})
	bodyOnly := f.create(t, map[string]any{"type": "trip", "tripId": trips[3].ID, "body": "Gò Công", "tripDisplayFields": []string{"routeEndpoints"}})
	archived := create(0, true)
	now := time.Now().UTC()
	if err := f.db.Model(&postModel.Post{}).Where("id = ?", archived.ID).Update("archived_at", &now).Error; err != nil {
		t.Fatal(err)
	}
	private := create(0, true)
	if err := f.db.Model(&postModel.Post{}).Where("id = ?", private.ID).Update("audience", enum.PostAudiencePrivate).Error; err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID]bool{posts[0].ID: true, posts[1].ID: true, posts[2].ID: true, posts[6].ID: true}
	read := func(path string, status int) postResponse.PostListResponse {
		t.Helper()
		out := f.send(t, 2, "GET", path, "", status)
		var page postResponse.PostListResponse
		if status == 200 {
			if err := json.Unmarshal(out.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	for _, base := range []string{"/posts?type=trip", "/feed?mode=explore&type=trip"} {
		t.Run(base, func(t *testing.T) {
			keyword := "  GO\u00a0 CÔNG  "
			query := base + "&q=" + url.QueryEscape(keyword) + "&limit=1"
			seen := map[uuid.UUID]bool{}
			cursor := ""
			var first postResponse.PostListResponse
			for pageNumber := 0; ; pageNumber++ {
				if pageNumber > len(posts) {
					t.Fatal("search pagination did not terminate")
				}
				page := read(query+cursor, 200)
				if pageNumber == 0 {
					first = page
				}
				for _, post := range page.Items {
					if !want[post.ID] || seen[post.ID] {
						t.Fatalf("unexpected/duplicate search result %s (body-only=%s)", post.ID, bodyOnly.ID)
					}
					seen[post.ID] = true
				}
				if !page.HasMore {
					break
				}
				if len(page.Items) != 1 || page.NextCursor == "" {
					t.Fatal("search was applied after pagination")
				}
				cursor = "&cursor=" + url.QueryEscape(page.NextCursor)
			}
			if len(seen) != len(want) {
				t.Fatalf("missing endpoint/name/completed-trip results: %+v", seen)
			}
			if first.NextCursor == "" {
				t.Fatal("fixture requires multiple result pages")
			}
			read(base+"&q=go+cong&limit=1&cursor="+url.QueryEscape(first.NextCursor), 200)
			read(base+"&q=ben+thanh&limit=1&cursor="+url.QueryEscape(first.NextCursor), 400)
			read(base+"&limit=1&cursor="+url.QueryEscape(first.NextCursor), 400)
			read(base+"&q=go&q=cong", 400)
			read(base+"&q="+strings.Repeat("a", 257), 400)
			if page := read(base+"&q=no+such+place", 200); page.Items == nil || len(page.Items) != 0 {
				t.Fatal("no results must be an empty page")
			}
			if page := read(base+"&q="+url.QueryEscape(f.users[0].Username), 200); len(page.Items) != 0 {
				t.Fatal("search matched author instead of route fields")
			}
			if page := read(base+"&q="+url.QueryEscape(`%_\`), 200); len(page.Items) != 1 || page.Items[0].ID != posts[8].ID {
				t.Fatalf("LIKE wildcards were not literal: %+v", page)
			}
			hidden := read(base+"&q=hidden+endpoints", 200)
			if len(hidden.Items) != 1 || hidden.Items[0].TripAttachment == nil || hidden.Items[0].TripAttachment.Origin != nil || hidden.Items[0].TripAttachment.Destination != nil {
				t.Fatal("name search changed hidden endpoint presentation")
			}
			normal, empty := read(base, 200), read(base+"&q="+url.QueryEscape(" \t\u00a0 "), 200)
			if len(normal.Items) != len(empty.Items) {
				t.Fatal("empty query changed normal list")
			}
			for i := range normal.Items {
				if normal.Items[i].ID != empty.Items[i].ID {
					t.Fatal("empty query changed ordering")
				}
			}
		})
	}
}
