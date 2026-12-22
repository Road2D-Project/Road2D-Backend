package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *PostController) WithUserAvatars(avatars *userview.AvatarResolver) *PostController {
	ctrl.avatars = avatars
	return ctrl
}
