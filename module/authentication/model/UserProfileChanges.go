package model

// UserProfileChanges contains only the fields an account owner may edit.
// Nil preserves a field; a pointer to an empty string clears it.
type UserProfileChanges struct {
	DisplayName *string
	Bio         *string
	VehicleName *string
	VehicleNote *string
}
