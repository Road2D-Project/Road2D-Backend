package enum

//go:generate go tool enumer -type=AssetSupport -json -text -sql
type AssetSupport int

const (
	COMMENT AssetSupport = iota
	POST
	MESSAGE
)
