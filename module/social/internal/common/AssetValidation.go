package common

import "github.com/google/uuid"

func ValidateAssetIDs(ids []uuid.UUID) error {
	if len(ids) > 6 {
		return ErrInvalidInput
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			return ErrInvalidInput
		}
		seen[id] = true
	}
	return nil
}
