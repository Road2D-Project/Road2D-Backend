package enum

//go:generate go tool enumer -type=TripDisplayField -json -text -sql -trimprefix=TripDisplay -transform=title-lower
type TripDisplayField int

const (
	TripDisplayStatus TripDisplayField = iota
	TripDisplayTotalDistance
	TripDisplayStartTime
	TripDisplayEndTime
	TripDisplayRouteEndpoints
	TripDisplayNote
)
