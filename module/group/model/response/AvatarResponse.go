package response

import "Road-To-Destination-BE/module/authentication/userview"

func (r *GroupMemberResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.UserId, URL: &r.AvatarURL}}
}

func (r *InvitationResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.UserId, URL: &r.AvatarURL}}
}

func (r *GroupMemberListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Members)
}

func (r *InvitationListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Invitations)
}

func (r *JoinRequestListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.JoinRequests)
}
