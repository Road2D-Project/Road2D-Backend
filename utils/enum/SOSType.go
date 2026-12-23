package enum

//go:generate go tool enumer -type=SOSType -json -text -sql -trimprefix=SOSType -transform=lower
type SOSType int

const (
	SOSTypeUnknown SOSType = iota
	SOSTypeBreakdown
	SOSTypeAccident
	SOSTypeHealth
)
