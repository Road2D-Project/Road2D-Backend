package common

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
)

// PostListOptions applies the same filters and ordering to feed and post lists.
type PostListOptions struct {
	SortBy       string   `json:"sortBy,omitempty"`
	SortOrder    string   `json:"sortOrder,omitempty"`
	MinDistanceM *float64 `json:"minDistanceM,omitempty"`
	MaxDistanceM *float64 `json:"maxDistanceM,omitempty"`
	MinDays      *int     `json:"minDays,omitempty"`
	MaxDays      *int     `json:"maxDays,omitempty"`
}

func (o *PostListOptions) Validate() error {
	if o.SortBy == "" {
		o.SortBy = "createdAt"
	}
	if o.SortOrder == "" {
		o.SortOrder = "desc"
	}
	if o.SortBy != "createdAt" && o.SortBy != "rating" && o.SortBy != "distance" {
		return ErrInvalidInput
	}
	if o.SortOrder != "asc" && o.SortOrder != "desc" {
		return ErrInvalidInput
	}
	for _, n := range []*float64{o.MinDistanceM, o.MaxDistanceM} {
		if n != nil && (*n < 0 || math.IsInf(*n, 0) || math.IsNaN(*n)) {
			return ErrInvalidInput
		}
	}
	for _, n := range []*int{o.MinDays, o.MaxDays} {
		if n != nil && *n < 1 {
			return ErrInvalidInput
		}
	}
	if o.MinDistanceM != nil && o.MaxDistanceM != nil && *o.MinDistanceM > *o.MaxDistanceM {
		return ErrInvalidInput
	}
	if o.MinDays != nil && o.MaxDays != nil && *o.MinDays > *o.MaxDays {
		return ErrInvalidInput
	}
	return nil
}

func (o PostListOptions) Scope(scope string) string {
	if o.SortBy == "createdAt" && o.SortOrder == "desc" && o.MinDistanceM == nil && o.MaxDistanceM == nil && o.MinDays == nil && o.MaxDays == nil {
		return scope
	}
	data, _ := json.Marshal(o)
	sum := sha256.Sum256(data)
	return scope + "/options/" + hex.EncodeToString(sum[:])
}
