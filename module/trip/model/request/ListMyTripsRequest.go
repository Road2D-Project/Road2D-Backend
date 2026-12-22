package request

type ListMyTripsRequest struct {
	TripListSortRequest
	Hidden string `form:"hidden" enums:"exclude,only,include"`
}
