package model

import "github.com/google/uuid"

// AuthUser is the current database identity retained for one authenticated request.
// It deliberately contains no credentials, contact details, or profile data.
type AuthUser struct {
	ID             uuid.UUID
	Username       string
	SessionVersion int64
}

func (user *User) AuthIdentity() *AuthUser {
	if user == nil {
		return nil
	}
	return &AuthUser{ID: user.ID, Username: user.Username, SessionVersion: user.SessionVersion}
}
