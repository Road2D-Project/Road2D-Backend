package controller

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

func searchBranch(t *testing.T, f *tripMembershipFixture, trip uuid.UUID, draft bool, split *uuid.UUID, names ...string) model.TripBranch {
	t.Helper()
	branch := model.TripBranch{TripID: trip, IsDraft: draft, SplitFromDestinationID: split}
	if draft {
		if err := f.db.Where("trip_id = ? AND is_draft", trip).First(&branch).Error; err != nil {
			t.Fatal(err)
		}
	} else if err := f.db.Create(&branch).Error; err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		pin := model.Destination{Name: name, Lat: 10 + float64(i)/10, Lng: 106 + float64(i)/10, Status: enum.Editing}
		if err := f.db.Create(&pin).Error; err != nil {
			t.Fatal(err)
		}
		stop := model.BranchDestination{TripBranchID: branch.ID, DestinationID: pin.ID, OrderInBranch: 10 * (i + 1)}
		if err := f.db.Create(&stop).Error; err != nil {
			t.Fatal(err)
		}
		branch.Stops = append(branch.Stops, stop)
	}
	return branch
}

func TestPublicTripSearchMatchesOnlyNameAndActualMainEndpointsBeforeLimit(t *testing.T) {
	f := newTripMembershipFixture(t)
	trips := make([]model.Trip, 10)
	for i := range trips {
		trips[i] = f.trip(t, true, 5)
	}
	a, b, c := trips[0], trips[1], trips[2]
	searchBranch(t, f, a.ID, false, nil, "TP.HCM", "Mỹ Tho", "Gò Công")
	searchBranch(t, f, b.ID, false, nil, "Gò Công", "Mỹ Tho")
	searchBranch(t, f, trips[3].ID, false, nil, "Bến Thành", "Đại học Công nghệ Thông tin")
	main := searchBranch(t, f, trips[4].ID, false, nil, "TP.HCM", "Gò Công", "Mỹ Tho")
	searchBranch(t, f, trips[4].ID, false, &main.Stops[0].DestinationID, "Gò Công", "Nhánh phụ")
	searchBranch(t, f, trips[5].ID, true, nil, "Gò Công")
	if err := f.db.Model(&model.Trip{}).Where("id = ?", c.ID).Update("name", "Một ngày ở Gò Công").Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.Trip{}).Where("id = ?", trips[6].ID).Update("note", "Gò Công").Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.Trip{}).Where("id = ?", trips[7].ID).Update("name", "Gò").Error; err != nil {
		t.Fatal(err)
	}
	searchBranch(t, f, trips[7].ID, false, nil, "Công", "Mỹ Tho")
	for i, values := range []map[string]any{{"name": "Gò Công", "visibility": false}, {"name": "Gò Công", "status": enum.TripCompleted}} {
		if err := f.db.Model(&model.Trip{}).Where("id = ?", trips[8+i].ID).Updates(values).Error; err != nil {
			t.Fatal(err)
		}
	}
	full := f.trip(t, true, 2)
	if err := f.db.Model(&model.Trip{}).Where("id = ?", full.ID).Update("name", "Gò Công").Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i, trip := range []model.Trip{a, b, c} {
		if err := f.db.Model(&model.Trip{}).Where("id = ?", trip.ID).Update("updated_at", now.Add(time.Duration(i-3)*time.Hour)).Error; err != nil {
			t.Fatal(err)
		}
	}
	// More than a full page of newer nonmatches makes filtering after LIMIT fail.
	noise := make([]model.Trip, 51)
	for i := range noise {
		noise[i] = model.Trip{OwnerID: f.users[0].ID, Name: "Unrelated discovery", Status: enum.TripPlanning, Visibility: true, MemberLimit: 5,
			InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "search-test"}
	}
	if err := f.db.Create(&noise).Error; err != nil {
		t.Fatal(err)
	}
	read := func(keyword, order string) []response.TripResponse {
		t.Helper()
		out := f.send(t, 1, "GET", "/public?q="+url.QueryEscape(keyword)+"&sortBy=updatedTime&sortOrder="+order, 200)
		var list response.TripListResponse
		if err := json.Unmarshal(out.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		return list.Trips
	}
	for _, keyword := range []string{"Gò Công", "  GO\t CÔNG\u00a0", norm.NFD.String("gò công")} {
		items := read(keyword, "asc")
		if len(items) != 3 || items[0].ID != a.ID || items[1].ID != b.ID || items[2].ID != c.ID {
			t.Fatalf("wrong phrase/visibility/order for %q: %+v", keyword, items)
		}
		if items[0].Destination == nil || items[0].Destination.Name != "Gò Công" || items[0].Destination.Lat == 0 || items[1].Origin == nil || items[1].Origin.Name != "Gò Công" {
			t.Fatal("search result markers do not use actual endpoints")
		}
		if items[2].Origin != nil || items[2].Destination != nil {
			t.Fatal("route-less name match invented endpoints")
		}
	}
	if items := read("Gò Công", "desc"); len(items) != 3 || items[0].ID != c.ID {
		t.Fatal("search discarded requested sorting")
	}
	limited, err := repository.NewTripRepository(f.db).ListTrips(t.Context(), model.TripListQuery{Scope: model.PublicTripsScope, Search: "go cong", Limit: 1})
	if err != nil || len(limited) != 1 || limited[0].Trip.ID != c.ID {
		t.Fatalf("search ran after limit: %+v %v", limited, err)
	}
	if items := read("no such phrase", "desc"); items == nil || len(items) != 0 {
		t.Fatal("no matches must return trips:[]")
	}
	literal := f.trip(t, true, 5)
	if err := f.db.Model(&model.Trip{}).Where("id = ?", literal.ID).Update("name", `Tuyến 100%_\ Đà Nẵng`).Error; err != nil {
		t.Fatal(err)
	}
	if items := read(`%_\`, "desc"); len(items) != 1 || items[0].ID != literal.ID {
		t.Fatalf("LIKE input is not literal: %+v", items)
	}
	f.send(t, 1, "GET", "/public?q=a&q=b", 400)
	f.send(t, 1, "GET", "/public?q="+strings.Repeat("a", 257), 400)
	f.send(t, 1, "GET", "?q=go", 400)
	var normal response.TripListResponse
	if err := json.Unmarshal(f.send(t, 1, "GET", "/public", 200).Body.Bytes(), &normal); err != nil {
		t.Fatal(err)
	}
	empty := read(" \t\u00a0 ", "desc")
	if len(empty) != len(normal.Trips) {
		t.Fatal("empty query changed normal listing")
	}
	for i := range empty {
		if empty[i].ID != normal.Trips[i].ID {
			t.Fatal("empty query changed list ordering")
		}
	}
}
