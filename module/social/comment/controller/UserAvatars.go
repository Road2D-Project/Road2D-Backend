package controller

import "Road-To-Destination-BE/module/authentication/userview"

func (ctrl *CommentController) WithUserAvatars(avatars *userview.AvatarResolver) *CommentController {
	ctrl.avatars = avatars
	return ctrl
}
