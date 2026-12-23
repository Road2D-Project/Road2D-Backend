package configuration

import (
	assetModel "Road-To-Destination-BE/module/asset/model"
	authModel "Road-To-Destination-BE/module/authentication/model"
	conversationModel "Road-To-Destination-BE/module/conversation/model"
	friendModel "Road-To-Destination-BE/module/friend/model"
	groupModel "Road-To-Destination-BE/module/group/model"
	notificationModel "Road-To-Destination-BE/module/notification/model"
	pollModel "Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/module/share/configuration/version"
	"Road-To-Destination-BE/module/share/outbox"
	bookmarkModel "Road-To-Destination-BE/module/social/bookmark/model"
	commentModel "Road-To-Destination-BE/module/social/comment/model"
	followModel "Road-To-Destination-BE/module/social/follow/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	ratingModel "Road-To-Destination-BE/module/social/rating/model"
	reactionModel "Road-To-Destination-BE/module/social/reaction/model"
	trackingModel "Road-To-Destination-BE/module/tracking/model"
	sosModel "Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/trip/model"

	"gorm.io/gorm"
)

// AutoMigrate runs versioned repairs, then aligns tables with the current models.
// The version list and the rules live in configuration/version.
func AutoMigrate(db *gorm.DB) error {
	if err := version.Apply(db); err != nil {
		return err
	}
	if err := db.AutoMigrate(
		&authModel.User{},
		&authModel.RevokedRefreshToken{},
		&friendModel.Friendship{},
		&groupModel.Group{},
		&groupModel.GroupMember{},
		&model.PlaceType{},
		&model.Location{},
		&model.Destination{},
		&model.Trip{},
		&model.TripMember{},
		&model.TripBranch{},
		&model.BranchDestination{},
		&model.Leg{},
		&model.Travel{},
		&trackingModel.CheckpointRecord{},
		&trackingModel.RedirectResultRecord{},
		&sosModel.SOS{},
		&conversationModel.Conversation{},
		&conversationModel.ConversationUserState{},
		&conversationModel.Message{},
		&conversationModel.MessageAttachment{},
		&outbox.Event{},
		&notificationModel.Notification{},
		&postModel.Post{},
		&ratingModel.PostRating{},
		&commentModel.PostComment{},
		&reactionModel.PostReaction{},
		&bookmarkModel.PostBookmark{},
		&followModel.UserFollow{},
		&assetModel.MediaAsset{},
		&assetModel.ProcessingAttempt{},
		&postModel.PostAsset{},
		&commentModel.CommentAsset{},
		&pollModel.Poll{},
		&pollModel.PollOption{},
		&pollModel.PollVote{},
	); err != nil {
		return err
	}
	return version.ApplyAfterModels(db)
}
