package controller

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// HandleSearchUsers finds accounts to befriend.
// Username and display-name matching supports phrases and near matches.
// A phone number matches only by normalized full-number equality.
// Partial numbers do not match. The phone itself is not returned.
//
// @Summary      Search users
// @Description  Ranked username/display-name phrase and fuzzy search. Full phone numbers are normalized for equality and never returned. Each row has relation none, outgoing, incoming, or friends.
// @Tags         friends
// @Produce      json
// @Security     BearerAuth
// @Param        q  query     string  true  "Username, display name, or a full phone number"
// @Param cursor query string false "Cursor scoped to viewer and query"
// @Param limit query int false "Page size, default 20, maximum 50"
// @Success      200  {object}  response.FriendSearchResponse
// @Failure      400  {object}  share.ErrorResponse
// @Failure      401  {object}  share.ErrorResponse
// @Failure      429  {object}  share.ErrorResponse
// @Failure 503 {object} share.ErrorResponse "Profile image lookup or signing unavailable"
// @Router       /friends/search [get]
func (ctrl *FriendController) HandleSearchUsers() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUserOrAbort(c)
		if user == nil {
			return
		}
		query := c.Request.URL.Query()
		for _, key := range []string{"q", "cursor", "limit"} {
			if len(query[key]) > 1 {
				jsonError(c, http.StatusBadRequest, "duplicate query parameter")
				return
			}
		}
		limit := 20
		if value, exists := c.GetQuery("limit"); exists {
			var err error
			limit, err = strconv.Atoi(value)
			if err != nil {
				jsonError(c, http.StatusBadRequest, "invalid limit")
				return
			}
		}
		list, err := ctrl.friendService().SearchPage(c.Request.Context(), user.ID, c.Query("q"), c.Query("cursor"), limit)
		if err != nil {
			mapFriendError(c, err)
			return
		}
		userview.WriteJSON(c, http.StatusOK, list, ctrl.avatars)
	}
}
