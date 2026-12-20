package request

type SetRatingRequest struct {
	Score int `json:"score" binding:"required,min=1,max=5" minimum:"1" maximum:"5"`
}
