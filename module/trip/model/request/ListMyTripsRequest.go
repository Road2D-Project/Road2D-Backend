package request

type ListMyTripsRequest struct {
	TripListSortRequest
	Hidden    string `form:"hidden" enums:"exclude,only,include"`
	Q         string `form:"q"`
	Status    string `form:"status"`
	TimePhase string `form:"timePhase"`
	Limit     *int   `form:"limit"`
	Cursor    string `form:"cursor"`
}
