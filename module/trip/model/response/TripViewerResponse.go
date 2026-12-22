package response

import (
	"Road-To-Destination-BE/module/trip/route"
	"Road-To-Destination-BE/utils/enum"
)

// TripViewerResponse is the detail payload used by the join screen. Admission
// is advisory here; the write endpoint checks again under the trip lock.
type TripViewerResponse struct {
	TripResponse
	Hidden             *bool                  `json:"hidden,omitempty"`
	Origin             *route.Endpoint        `json:"origin" extensions:"x-nullable"`
	Destination        *route.Endpoint        `json:"destination" extensions:"x-nullable"`
	ActiveMemberCount  int                    `json:"activeMemberCount"`
	MyMembershipStatus *enum.MembershipStatus `json:"myMembershipStatus" swaggertype:"string" extensions:"x-nullable"`
	CanRequestJoin     bool                   `json:"canRequestJoin"`
}
