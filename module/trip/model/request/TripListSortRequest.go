package request

type TripListSortRequest struct {
	SortBy    string `form:"sortBy" enums:"startTime,endTime,createdTime,updatedTime"`
	SortOrder string `form:"sortOrder" enums:"asc,desc"`
}
