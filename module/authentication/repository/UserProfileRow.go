package repository

import "Road-To-Destination-BE/module/authentication/model"

// UserProfileRow is a read projection; credentials are never selected.
type UserProfileRow struct {
	model.User
	FollowerCount      int64
	FollowingCount     int64
	ViewerIsFollowing  bool
	FriendRelation     string
	CompletedTripCount int64
	TotalDistanceM     float64
}
