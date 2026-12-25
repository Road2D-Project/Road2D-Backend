package controller

import (
	"errors"
	"net/http"

	"Road-To-Destination-BE/module/authentication/model/request"
	"Road-To-Destination-BE/module/authentication/model/response"
	"Road-To-Destination-BE/module/authentication/repository"
	"Road-To-Destination-BE/module/authentication/service"
	"github.com/gin-gonic/gin"
)

// HandleEmailLogin authenticates using the registered email and password.
// @Summary Login with email
// @Tags auth
// @Accept json
// @Produce json
// @Param body body request.EmailLoginRequest true "Email and password"
// @Success 200 {object} response.LoginEnvelope
// @Failure 400,401,429,503 {object} share.ErrorResponse
// @Router /auth/user/login/email [post]
func (ctrl AuthenticationController) HandleEmailLogin() gin.HandlerFunc {
	return func(c *gin.Context) {
		var input request.EmailLoginRequest
		if err := c.ShouldBind(&input); err != nil {
			jsonBindError(c, err)
			return
		}
		if !ctrl.allowAuthAccount(c, "login-email", input.Email) {
			return
		}
		access, refresh, err := service.LoginByEmail(c.Request.Context(), repository.NewUserRepository(ctrl.db), input)
		if err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, service.ErrAuthUnavailable) || errors.Is(err, service.ErrJWTConfiguration) {
				status = http.StatusServiceUnavailable
			}
			jsonError(c, status, http.StatusText(status))
			return
		}
		c.JSON(http.StatusOK, response.LoginEnvelope{Data: response.LoginResponse{AccessToken: access, RefreshToken: refresh}})
	}
}
