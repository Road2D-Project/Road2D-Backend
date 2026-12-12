package request

import "encoding/json"

type UpdateConversationRequest struct {
	Name   *string         `json:"name"`
	AvtURL json.RawMessage `json:"avt_url" swaggertype:"string"`
}
