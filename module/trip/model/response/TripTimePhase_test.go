package response

import (
	"testing"
	"time"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
)

func TestTimePhaseUsesServerInstantAndHalfOpenSchedule(t *testing.T) {
	start := time.Date(2026, 12, 22, 10, 0, 0, 0, time.FixedZone("ICT", 7*60*60))
	end := start.Add(time.Hour)
	for _, tc := range []struct {
		name string
		now  time.Time
		want TripTimePhase
	}{
		{"before start", start.Add(-time.Nanosecond), TripUpcoming},
		{"exact start", start.UTC(), TripOngoing},
		{"before end", end.Add(-time.Nanosecond), TripOngoing},
		{"exact end", end.UTC(), TripPast},
		{"after end", end.Add(time.Hour), TripPast},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := TimePhaseAt(&start, &end, tc.now)
			if got == nil || *got != tc.want {
				t.Fatalf("phase=%v want %s", got, tc.want)
			}
		})
	}
}

func TestTimePhaseIsNullWithoutCompleteValidSchedule(t *testing.T) {
	now := time.Now().UTC()
	before := now.Add(-time.Hour)
	for _, bounds := range [][2]*time.Time{{nil, nil}, {&now, nil}, {nil, &now}, {&now, &before}} {
		if got := TimePhaseAt(bounds[0], bounds[1], now); got != nil {
			t.Fatalf("incomplete/invalid schedule classified as %s", *got)
		}
	}
}

func TestTimePhaseDoesNotReuseOperationalTripStatus(t *testing.T) {
	now := time.Now().UTC()
	start, end := now.Add(time.Hour), now.Add(2*time.Hour)
	trip := model.Trip{Status: enum.TripCompleted, StartTime: &start, EndTime: &end}
	out := FromTripAt(&trip, nil, now)
	if out.TimePhase == nil || *out.TimePhase != TripUpcoming || out.Status != enum.TripCompleted {
		t.Fatal("schedule phase changed or reused operational status")
	}
}
