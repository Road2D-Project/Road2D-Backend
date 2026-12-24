package controller

import (
	"net/http"

	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/model/response"
	"Road-To-Destination-BE/module/authentication/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (ctrl AuthenticationController) writeUserProfile(c *gin.Context, target uuid.UUID) {
	c.Header("Cache-Control", "private, no-store")
	actor := middleware.GetCurrentUser(c)
	if actor == nil || actor.ID == uuid.Nil {
		jsonError(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	row, err := repository.NewUserRepository(ctrl.db).FindUserProfile(c.Request.Context(), actor.ID, target)
	if err != nil {
		mapProfileError(c, err)
		return
	}
	if err := ctrl.resolveAvatarURL(c, &row.User); err != nil {
		mapImageError(c, err)
		return
	}
	out := response.UserToUserProfileResponse(&row.User, actor.ID == target)
	out.FollowerCount, out.FollowingCount, out.ViewerIsFollowing = row.FollowerCount, row.FollowingCount, row.ViewerIsFollowing
	out.FriendRelation, out.CompletedTripCount = row.FriendRelation, row.CompletedTripCount
	out.TotalDistanceM = row.TotalDistanceM
	c.JSON(http.StatusOK, out)
}
