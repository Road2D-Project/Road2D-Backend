package controller

import (
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/objectStorage"

	"github.com/gin-gonic/gin"
)

func (ctrl AuthenticationController) resolveAvatarURL(c *gin.Context, user *model.User) error {
	user.AvatarURL = nil
	user.CoverURL = nil
	for _, image := range []struct {
		path      *string
		url       **string
		namespace string
	}{
		{user.AvatarPath, &user.AvatarURL, objectStorage.AvatarNamespace},
		{user.CoverPath, &user.CoverURL, objectStorage.ProfileCoverNamespace},
	} {
		if image.path == nil || *image.path == "" {
			continue
		}
		if err := objectStorage.ValidateOwnedPath(user.ID.String(), *image.path); err != nil {
			return err
		}
		url, err := ctrl.storage.DownloadURL(c.Request.Context(), image.namespace, *image.path)
		if err != nil {
			return err
		}
		*image.url = &url
	}
	return nil
}
