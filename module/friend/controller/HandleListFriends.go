package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HandleListFriends lists accepted friends, optionally filtered by name.
//
// @Summary      List friends
// @Description  Accepted friends of the caller, with count. Optional q matches username or display name (exact, then prefix, then substring).
// @Tags         friends
// @Produce      json
// @Security     BearerAuth
// @Param        q  query     string  false  "Username or display-name filter"
// @Param excludeTripId query string false "Exclude active, pending and invited members of a trip you belong to" format(uuid)
// @Success      200  {object}  response.FriendListResponse
// @Failure      401  {object}  share.ErrorResponse
// @Failure 503 {object} share.ErrorResponse "Profile image lookup or signing unavailable"
// @Router       /friends [get]
func (ctrl *FriendController) HandleListFriends() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		var excluded []uuid.UUID
		if raw, present := c.GetQuery("excludeTripId"); present {
			id, err := uuid.Parse(raw)
			if err != nil || id == uuid.Nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid excludeTripId"})
				return
			}
			excluded = append(excluded, id)
		}
		list, err := ctrl.friendService().ListFriends(c.Request.Context(), user.ID, c.Query("q"), excluded...)
		if err != nil {
			mapFriendError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, list, ctrl.avatars)
	}
}
