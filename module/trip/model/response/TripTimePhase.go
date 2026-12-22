package response

import "time"

type TripTimePhase string

const (
	TripUpcoming TripTimePhase = "upcoming"
	TripOngoing  TripTimePhase = "ongoing"
	TripPast     TripTimePhase = "past"
)

// Schedule phases are independent of the trip's operational status. Missing or
// invalid schedule bounds cannot be classified. The interval is [start, end).
func TimePhaseAt(start, end *time.Time, now time.Time) *TripTimePhase {
	if start == nil || end == nil || end.Before(*start) {
		return nil
	}
	phase := TripPast
	if now.Before(*start) {
		phase = TripUpcoming
	} else if now.Before(*end) {
		phase = TripOngoing
	}
	return &phase
}
