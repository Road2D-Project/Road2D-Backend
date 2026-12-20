package request

import "Road-To-Destination-BE/module/share"

type UpdateUserProfileRequest struct {
	DisplayName share.Optional[string] `json:"displayName" swaggertype:"string"`
	Bio         share.Optional[string] `json:"bio" swaggertype:"string"`
	VehicleName share.Optional[string] `json:"vehicleName" swaggertype:"string"`
	VehicleNote share.Optional[string] `json:"vehicleNote" swaggertype:"string"`
}
