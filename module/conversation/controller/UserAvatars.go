package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *ChatController) WithUserAvatars(avatars *userview.AvatarResolver) *ChatController {
	ctrl.avatars = avatars
	return ctrl
}
