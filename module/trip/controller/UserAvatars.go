package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *TripController) WithUserAvatars(avatars *userview.AvatarResolver) *TripController {
	ctrl.avatars = avatars
	return ctrl
}
