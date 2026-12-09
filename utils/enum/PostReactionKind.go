package enum

// PostReactionKind starts with one reaction per user and post.
//
//go:generate go tool enumer -type=PostReactionKind -json -text -sql -trimprefix=PostReactionKind -transform=lower
type PostReactionKind int

const (
	PostReactionKindLike PostReactionKind = iota
)
