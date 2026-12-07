package enum

// FeedMode selects a query; feeds are not persisted entities.
//
//go:generate go tool enumer -type=FeedMode -json -text -sql -trimprefix=FeedMode -transform=lower
type FeedMode int

const (
	FeedModeHome FeedMode = iota
	FeedModeExplore
)
