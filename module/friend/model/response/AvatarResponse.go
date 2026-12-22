package response

import "Road-To-Destination-BE/module/authentication/userview"

func (r *FriendResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.UserID, URL: &r.AvatarURL}}
}

func (r *FriendRequestResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.UserID, URL: &r.AvatarURL}}
}

func (r *FriendSearchHit) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.UserID, URL: &r.AvatarURL}}
}

func (r *FriendListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Friends)
}

func (r *FriendRequestListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Requests)
}

func (r *FriendSearchResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Users)
}
