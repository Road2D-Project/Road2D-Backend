package middleware

import (
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/share"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AuthUserRepository interface {
	FindAuthUserByUsername(ctx context.Context, username string) (*model.AuthUser, error)
}

type AuthenticationMiddleware struct {
	userRepo AuthUserRepository
}

func NewAuthenticationMiddleware(userRepo AuthUserRepository) *AuthenticationMiddleware {
	return &AuthenticationMiddleware{userRepo: userRepo}
}

func (auth *AuthenticationMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Authorization header is empty"))
			return
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Authorization header is invalid"))
			return
		}

		tokenString := parts[1]
		claims, err := service.VerifyAccessToken(tokenString)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Invalid token"))
			return
		}
		username, ok := claims["username"].(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Invalid token payload"))
			return
		}

		authorizedUser, err := auth.userRepo.FindAuthUserByUsername(c.Request.Context(), username)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, share.NewError(http.StatusServiceUnavailable, "Authentication temporarily unavailable"))
			return
		}
		if err == nil && authorizedUser != nil {
			if err := service.ValidateAuthUserSession(claims, authorizedUser); err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Session has expired"))
				return
			}
			sid, _ := claims["sid"].(string)
			if sid != "" {
				checker, ok := auth.userRepo.(interface {
					IsLoginSessionRevoked(context.Context, string) (bool, error)
				})
				if !ok {
					c.AbortWithStatusJSON(http.StatusServiceUnavailable, share.NewError(http.StatusServiceUnavailable, "Session validation unavailable"))
					return
				}
				revoked, err := checker.IsLoginSessionRevoked(c.Request.Context(), sid)
				if err != nil {
					c.AbortWithStatusJSON(http.StatusServiceUnavailable, share.NewError(http.StatusServiceUnavailable, "Authentication temporarily unavailable"))
					return
				}
				if revoked {
					c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Session has expired"))
					return
				}
			}
			c.Set("currentUser", authorizedUser)
			expiresAt, _ := service.ClaimsExpiry(claims)
			version, _ := service.ClaimsSessionVersion(claims)
			tokenID, _ := claims["jti"].(string)
			c.Set(accessSessionKey, AccessSession{TokenID: tokenID, SessionID: sid, SessionVersion: version, ExpiresAt: expiresAt})
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusUnauthorized, share.NewError(http.StatusUnauthorized, "Unauthorized"))
	}
}
func GetCurrentUser(c *gin.Context) *model.AuthUser {
	user, exists := c.Get("currentUser")
	if !exists {
		return nil
	}
	identity, _ := user.(*model.AuthUser)
	return identity
}
func GetCurrentUsername(c *gin.Context) string {
	user := GetCurrentUser(c)
	if user != nil {
		return user.Username
	}
	return ""
}
