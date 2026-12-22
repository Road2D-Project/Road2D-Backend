package response

import "Road-To-Destination-BE/module/authentication/userview"

func (r *TripMemberResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.UserID, URL: &r.AvatarURL}}
}

func (r *TripMemberListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Members)
}

func (r *TripInvitationListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Invitations)
}

func (r *TripJoinRequestListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.JoinRequests)
}
