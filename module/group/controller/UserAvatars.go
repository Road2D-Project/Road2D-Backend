package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *GroupController) WithUserAvatars(avatars *userview.AvatarResolver) *GroupController {
	ctrl.avatars = avatars
	return ctrl
}
