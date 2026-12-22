package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *FriendController) WithUserAvatars(avatars *userview.AvatarResolver) *FriendController {
	ctrl.avatars = avatars
	return ctrl
}
