package response

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPersonalHiddenFlagIsNotPartOfPublicResponse(t *testing.T) {
	public, err := json.Marshal(TripListResponse{Trips: []TripResponse{{Name: "public"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(public), `"hidden"`) {
		t.Fatal("public response contains personal hidden flag")
	}
	personal, err := json.Marshal(MyTripListResponse{Trips: []MyTripResponse{{TripResponse: TripResponse{Name: "mine"}, Hidden: false}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(personal), `"hidden":false`) {
		t.Fatal("My Trips must include explicit false")
	}
}
