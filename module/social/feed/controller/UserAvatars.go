package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *FeedController) WithUserAvatars(avatars *userview.AvatarResolver) *FeedController {
	ctrl.avatars = avatars
	return ctrl
}
