package request

import "Road-To-Destination-BE/utils/enum"

type SetReactionRequest struct {
	Kind *enum.PostReactionKind `json:"kind" binding:"required" swaggertype:"string" enums:"like"`
}
