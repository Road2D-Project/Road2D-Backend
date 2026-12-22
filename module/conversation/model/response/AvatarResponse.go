package response

import "Road-To-Destination-BE/module/authentication/userview"

func (r *ConversationListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Conversations)
}

func (r *MessageListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Messages)
}

func (r *ConversationMediaListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Media)
}

func (r *ConversationLinksListResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return userview.Targets(r.Links)
}

func (r *MessageResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil || r.SenderID == nil || r.DeletedAt != nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: *r.SenderID, URL: &r.SenderAvatarURL}}
}

func (r *ConversationMedia) AvatarTargets() []userview.AvatarTarget {
	if r == nil || r.SenderID == nil || false {
		return nil
	}
	return []userview.AvatarTarget{{UserID: *r.SenderID, URL: &r.SenderAvatarURL}}
}

func (r *ConversationLink) AvatarTargets() []userview.AvatarTarget {
	if r == nil || r.SenderID == nil || false {
		return nil
	}
	return []userview.AvatarTarget{{UserID: *r.SenderID, URL: &r.SenderAvatarURL}}
}

func (r *MessagePreview) AvatarTargets() []userview.AvatarTarget {
	if r == nil || r.SenderID == nil || r.Deleted {
		return nil
	}
	return []userview.AvatarTarget{{UserID: *r.SenderID, URL: &r.SenderAvatarURL}}
}

func (r *ConversationResponse) AvatarTargets() []userview.AvatarTarget {
	if r == nil {
		return nil
	}
	return r.LastMessagePreview.AvatarTargets()
}
