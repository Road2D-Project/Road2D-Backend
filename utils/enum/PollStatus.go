package enum

//go:generate go tool enumer -type=PollStatus -json -text -sql -trimprefix=PollStatus -transform=lower
type PollStatus int

const (
	PollStatusOpen PollStatus = iota
	PollStatusClosed
	PollStatusCancelled
)
