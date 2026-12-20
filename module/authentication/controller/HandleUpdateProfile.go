package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/model/request"
	"Road-To-Destination-BE/module/authentication/repository"
	"Road-To-Destination-BE/module/authentication/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HandleUpdateProfile updates only the authenticated user's editable profile.
// @Summary Update my profile
// @Description Supply at least one of displayName (max 100 characters), bio (max 500), vehicleName (max 100), vehicleNote (max 200). Values are trimmed. Omitted fields are preserved; null or empty clears a field. A cleared displayName falls back to username when read. Vehicle notes are owner-only. Username, email, phone, avatar and credentials cannot be changed here. Refetch GET /auth/user/me after success.
// @Tags auth
// @Accept json
// @Security BearerAuth
// @Param body body request.UpdateUserProfileRequest true "Changed profile fields"
// @Success 204 "Profile saved"
// @Failure 400,401,404,413,429,503 {object} share.ErrorResponse
// @Router /auth/user/me [patch]
func (ctrl AuthenticationController) HandleUpdateProfile() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		actor := middleware.GetCurrentUser(c)
		if actor == nil || actor.ID == uuid.Nil {
			jsonError(c, http.StatusUnauthorized, "Unauthorized")
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024))
		decoder.DisallowUnknownFields()
		var in request.UpdateUserProfileRequest
		err := decoder.Decode(&in)
		if err == nil {
			var extra any
			if next := decoder.Decode(&extra); next != io.EOF {
				err = next
				if err == nil {
					err = service.ErrInvalidProfile
				}
			}
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				jsonError(c, http.StatusRequestEntityTooLarge, "profile request too large")
			} else {
				jsonError(c, http.StatusBadRequest, "invalid profile request")
			}
			return
		}
		err = service.NewProfileService(repository.NewUserRepository(ctrl.db)).UpdateProfile(c.Request.Context(), actor.ID, in)
		if err != nil {
			mapProfileError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func mapProfileError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidProfile):
		jsonError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, repository.ErrUserNotFound):
		jsonError(c, http.StatusNotFound, "user not found")
	default:
		jsonError(c, http.StatusServiceUnavailable, "Profile temporarily unavailable")
	}
}
