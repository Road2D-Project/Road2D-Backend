package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *BookmarkController) WithUserAvatars(avatars *userview.AvatarResolver) *BookmarkController {
	ctrl.avatars = avatars
	return ctrl
}
