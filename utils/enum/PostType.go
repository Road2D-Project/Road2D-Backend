package enum

// PostType classifies posts by their optional location or trip context.
//
//go:generate go tool enumer -type=PostType -json -text -sql -trimprefix=PostType -transform=lower
type PostType int

const (
	PostTypeCommon PostType = iota
	PostTypeExperiment
)
