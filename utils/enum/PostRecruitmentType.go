package enum

//go:generate go tool enumer -type=PostRecruitmentType -json -text -sql -trimprefix=PostRecruitment -transform=lower
type PostRecruitmentType int

const (
	PostRecruitmentDriver PostRecruitmentType = iota
	PostRecruitmentPassenger
	PostRecruitmentGroup
)
