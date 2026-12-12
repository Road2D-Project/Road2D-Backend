package enum

//go:generate go tool enumer -type=AssetStatus -json -text -sql
type AssetStatus int

const (
	PENDING AssetStatus = iota
	CONFIRMED
	DELETING
	DELETED
	PROCESSING
	READY
	REJECTED
)
