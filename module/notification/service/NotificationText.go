package service

import (
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/model/response"
	"encoding/json"
	"fmt"
)

func notificationText(row model.Notification, actor *response.Actor) (string, string) {
	name := "Một người dùng"
	if actor != nil {
		name = actor.DisplayName
	}
	var data model.Data
	_ = json.Unmarshal(row.Data, &data)
	switch row.Type {
	case model.FollowCreated:
		return "Người theo dõi mới", name + " đã theo dõi bạn."
	case model.PostReacted:
		return "Lượt thích mới", name + " đã thích bài viết của bạn."
	case model.PostCommented:
		return "Bình luận mới", name + " đã bình luận bài viết của bạn."
	case model.PostReplied:
		return "Phản hồi mới", name + " đã phản hồi bình luận."
	case model.PostRated:
		return "Đánh giá mới", name + " đã đánh giá chuyến đi của bạn."
	case model.FriendRequested:
		return "Lời mời kết bạn", name + " đã gửi lời mời kết bạn."
	case model.FriendAccepted:
		return "Kết bạn thành công", name + " đã chấp nhận lời mời kết bạn."
	case model.TripJoinRequested:
		return "Yêu cầu tham gia chuyến đi", fmt.Sprintf("%s muốn tham gia chuyến %s.", name, data.TripName)
	case model.TripJoinAccepted:
		return "Yêu cầu tham gia được duyệt", fmt.Sprintf("%s đã duyệt yêu cầu tham gia chuyến %s của bạn.", name, data.TripName)
	case model.TripJoinRejected:
		return "Yêu cầu tham gia bị từ chối", fmt.Sprintf("%s đã từ chối yêu cầu tham gia chuyến %s của bạn.", name, data.TripName)
	case model.TripInvitationCreated:
		return "Lời mời tham gia chuyến đi", fmt.Sprintf("%s mời bạn tham gia chuyến %s.", name, data.TripName)
	case model.TripInvitationSuggested:
		return "Đề xuất mời thành viên", fmt.Sprintf("%s đề xuất mời một thành viên vào chuyến %s.", name, data.TripName)
	case model.TripSuggestionRejected:
		return "Đề xuất mời bị từ chối", fmt.Sprintf("%s đã từ chối đề xuất mời thành viên của bạn vào chuyến %s.", name, data.TripName)
	case model.TripInvitationAccepted:
		return "Lời mời được chấp nhận", fmt.Sprintf("%s đã chấp nhận lời mời tham gia chuyến %s.", name, data.TripName)
	case model.TripInvitationDeclined:
		return "Lời mời bị từ chối", fmt.Sprintf("%s đã từ chối lời mời tham gia chuyến %s.", name, data.TripName)
	default:
		return "Thông báo mới", "Bạn có một thông báo mới."
	}
}
