package response

import (
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/utils"
)

type UserProfileResponse struct {
	utils.Base
	Username           string  `json:"username"`
	DisplayName        string  `json:"displayName"`
	Bio                string  `json:"bio"`
	VehicleName        string  `json:"vehicleName"`
	VehicleNote        *string `json:"vehicleNote,omitempty"`
	Email              string  `json:"email,omitempty"`
	NumberPhone        string  `json:"numberPhone,omitempty"`
	AvatarURL          *string `json:"avatarUrl,omitempty"`
	CoverURL           *string `json:"coverUrl,omitempty"`
	FollowerCount      int64   `json:"followerCount"`
	FollowingCount     int64   `json:"followingCount"`
	ViewerIsFollowing  bool    `json:"viewerIsFollowing"`
	FriendRelation     string  `json:"friendRelation"`
	CompletedTripCount int64   `json:"completedTripCount"`
	TotalDistanceM     float64 `json:"totalDistanceM"`
}

func UserToUserProfileResponse(user *model.User, isOwner bool) UserProfileResponse {
	response := UserProfileResponse{
		Base:        user.Base,
		Username:    user.Username,
		DisplayName: user.ProfileDisplayName(),
		Bio:         user.Bio,
		VehicleName: user.VehicleName,
		AvatarURL:   user.AvatarURL,
		CoverURL:    user.CoverURL,
	}
	if isOwner {
		response.VehicleNote = &user.VehicleNote
		response.NumberPhone = user.NumberPhone
		response.Email = user.Email
	}
	return response
}
