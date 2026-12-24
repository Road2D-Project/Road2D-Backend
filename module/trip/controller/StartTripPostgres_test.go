package controller

import (
	"net/http"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
)

func TestStartTripHTTPReturnsConflictForActiveMember(t *testing.T) {
	f := newTripMembershipFixture(t)
	first, second := f.trip(t, true, 10), f.trip(t, true, 10)
	if err := f.db.Model(&model.Trip{}).Where("id = ?", first.ID).Update("status", enum.TripActive).Error; err != nil {
		t.Fatal(err)
	}
	result := f.send(t, 0, http.MethodPatch, "/"+second.ID.String()+"/active", http.StatusConflict)
	if !strings.Contains(result.Body.String(), "active or staying trip") {
		t.Fatalf("conflict response: %s", result.Body.String())
	}
	var trip model.Trip
	if err := f.db.First(&trip, "id = ?", second.ID).Error; err != nil || trip.Status != enum.TripPlanning {
		t.Fatalf("conflicting trip changed: %v %v", trip.Status, err)
	}
}
