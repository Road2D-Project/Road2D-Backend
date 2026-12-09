package enum

// PostAudience is independent of trip membership and friendship.
//
//go:generate go tool enumer -type=PostAudience -json -text -sql -trimprefix=PostAudience -transform=lower
type PostAudience int

const (
	PostAudienceAuthenticated PostAudience = iota
	PostAudienceFollowers
	PostAudiencePrivate
)
