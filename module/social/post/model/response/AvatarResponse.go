package response

import "Road-To-Destination-BE/module/authentication/userview"

func (r *PostResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return r.Author.AvatarTargets()
}
