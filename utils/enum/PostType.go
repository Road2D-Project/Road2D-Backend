package enum

// PostType is stored explicitly; attachments never determine the type.
//
//go:generate go tool enumer -type=PostType -json -text -sql -trimprefix=PostType -transform=lower
type PostType int

const (
	PostTypeNormal PostType = iota
	PostTypeRecruitment
	PostTypeTrip
)
