package share

import (
	"bytes"
	"encoding/json"
)

// Optional distinguishes omission from an explicit null or value in PATCH input.
type Optional[T any] struct {
	Present bool
	Null    bool
	Value   T
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	var value T
	isNull := bytes.Equal(bytes.TrimSpace(data), []byte("null"))
	if !isNull {
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
	}
	o.Present, o.Null, o.Value = true, isNull, value
	return nil
}
