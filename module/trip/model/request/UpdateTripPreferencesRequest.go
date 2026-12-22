package request

// A pointer distinguishes explicit false (unhide) from an omitted field.
type UpdateTripPreferencesRequest struct {
	Hidden *bool `json:"hidden" binding:"required"`
}
