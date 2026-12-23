package request

type ListPublicTripsRequest struct {
	TripListSortRequest
	Q string `form:"q"`
}
