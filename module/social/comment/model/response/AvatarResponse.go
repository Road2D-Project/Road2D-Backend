package response

import "Road-To-Destination-BE/module/authentication/userview"

func (r *CommentResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return r.Author.AvatarTargets()
}
