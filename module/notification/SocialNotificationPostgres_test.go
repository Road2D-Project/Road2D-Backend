package notification_test

import (
	"errors"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/notification/model"
	commentRequest "Road-To-Destination-BE/module/social/comment/model/request"
	commentRepository "Road-To-Destination-BE/module/social/comment/repository"
	commentService "Road-To-Destination-BE/module/social/comment/service"
	postModel "Road-To-Destination-BE/module/social/post/model"
	ratingRepository "Road-To-Destination-BE/module/social/rating/repository"
	reactionRepository "Road-To-Destination-BE/module/social/reaction/repository"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func TestSocialEventsArePrivateIdempotentAndAtomic(t *testing.T) {
	db := notificationDB(t)
	owner, actor, other := notificationUser(t, db), notificationUser(t, db), notificationUser(t, db)
	post := postModel.Post{AuthorID: &owner.ID, Type: enum.PostTypeNormal, Audience: enum.PostAudienceAuthenticated, Body: "visible", ClientOperationID: uuid.New(), RequestHash: strings.Repeat("a", 64), Revision: 1}
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	reactions := reactionRepository.NewReactionRepository(db)
	for range 2 {
		if err := reactions.Set(t.Context(), actor.ID, post.ID); err != nil {
			t.Fatal(err)
		}
	}
	assertNotification(t, db, owner.ID, actor.ID, model.PostReacted, 1)
	if err := reactions.Set(t.Context(), owner.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, owner.ID, owner.ID, model.PostReacted, 0)
	comments := commentRepository.NewCommentRepository(db)
	svc := commentService.NewCommentService(comments.Transaction, comments, nil)
	request := commentRequest.CreateCommentRequest{ClientOperationID: uuid.New(), Body: "hello"}
	first, err := svc.Create(t.Context(), actor.ID, post.ID, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(t.Context(), actor.ID, post.ID, request); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, owner.ID, actor.ID, model.PostCommented, 1)
	reply := commentRequest.CreateCommentRequest{ClientOperationID: uuid.New(), ParentCommentID: &first.ID, Body: "reply"}
	if _, err := svc.Create(t.Context(), other.ID, post.ID, reply); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, owner.ID, other.ID, model.PostReplied, 1)
	assertNotification(t, db, actor.ID, other.ID, model.PostReplied, 1)
	// A private post no longer visible to the original commenter does not send a reply to them.
	if err := db.Model(&post).Update("audience", enum.PostAudiencePrivate).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(t.Context(), owner.ID, post.ID, commentRequest.CreateCommentRequest{ClientOperationID: uuid.New(), ParentCommentID: &first.ID, Body: "private"}); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, actor.ID, owner.ID, model.PostReplied, 0)
	// An outbox failure rolls the interaction back.
	post2 := postModel.Post{AuthorID: &owner.ID, Type: enum.PostTypeNormal, Audience: enum.PostAudienceAuthenticated, Body: "visible", ClientOperationID: uuid.New(), RequestHash: strings.Repeat("b", 64), Revision: 1}
	if err := db.Create(&post2).Error; err != nil {
		t.Fatal(err)
	}
	injected := rejectNotificationOutbox(t, db)
	if err := reactions.Set(t.Context(), actor.ID, post2.ID); !errors.Is(err, injected) {
		t.Fatalf("reaction failure=%v", err)
	}
	assertNotification(t, db, owner.ID, actor.ID, model.PostReacted, 1)
	var count int64
	if err := db.Table("post_reactions").Where("post_id=? AND user_id=?", post2.ID, actor.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("failed notification committed reaction")
	}
}

func TestFirstRatingNotifiesOnce(t *testing.T) {
	db := notificationDB(t)
	owner, actor := notificationUser(t, db), notificationUser(t, db)
	trip := tripModel.Trip{OwnerID: owner.ID, Name: "trip", Status: enum.TripCompleted, TripType: enum.TripTypeBronze, MemberLimit: 5, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
	if err := db.Create(&trip).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&tripModel.TripMember{TripID: trip.ID, UserID: actor.ID, Role: enum.TripRoleMember, Status: enum.MembershipActive, Nickname: "rider"}).Error; err != nil {
		t.Fatal(err)
	}
	post := postModel.Post{AuthorID: &owner.ID, Type: enum.PostTypeTrip, Audience: enum.PostAudienceAuthenticated, TripID: &trip.ID, HasTripAttachment: true, Body: "trip", ClientOperationID: uuid.New(), RequestHash: strings.Repeat("c", 64), Revision: 1}
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	ratings := ratingRepository.NewRatingRepository(db)
	for _, score := range []int{5, 5, 4} {
		if err := ratings.Set(t.Context(), actor.ID, post.ID, score); err != nil {
			t.Fatal(err)
		}
	}
	assertNotification(t, db, owner.ID, actor.ID, model.PostRated, 1)
}
