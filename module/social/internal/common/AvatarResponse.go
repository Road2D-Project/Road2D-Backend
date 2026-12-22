package common

import "Road-To-Destination-BE/module/authentication/userview"

func (r *UserProfile) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.ID, URL: &r.AvatarURL}}
}

func (r *Page[T]) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Items)
}
