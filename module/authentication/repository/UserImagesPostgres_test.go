package repository

import (
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/share/configuration"
	"github.com/google/uuid"
)

func TestProfileCoverPersistenceDoesNotChangeAvatar(t *testing.T) {
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	// Running the migration again must preserve the new data and old columns.
	user := model.User{Username: "profile-images", Email: "images@example.test", Password: "test"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	avatar := user.ID.String() + "/" + uuid.NewString() + ".png"
	cover := user.ID.String() + "/" + uuid.NewString() + ".jpeg"
	if _, err := NewUserAvatarRepository(db, nil).SetImagePath(t.Context(), user.ID.String(), avatar); err != nil {
		t.Fatal(err)
	}
	repo := NewUserCoverRepository(db, nil)
	if _, err := repo.SetImagePath(t.Context(), user.ID.String(), cover); err != nil {
		t.Fatal(err)
	}
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	profile, err := NewUserRepository(db).FindUserProfile(t.Context(), user.ID, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.User.AvatarPath == nil || *profile.User.AvatarPath != avatar || profile.User.CoverPath == nil || *profile.User.CoverPath != cover {
		t.Fatal("image columns were mixed or lost during migration")
	}
	paths, err := NewUserRepository(db).FindAvatarPaths(t.Context(), []uuid.UUID{user.ID})
	if err != nil || paths[user.ID] == nil || *paths[user.ID] != avatar {
		t.Fatalf("batch avatar projection: %v", err)
	}
	if err := repo.ClearImagePath(t.Context(), user.ID.String()); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&user, "id=?", user.ID).Error; err != nil {
		t.Fatal(err)
	}
	// Use a fresh model: GORM preserves old pointer fields for NULL database values.
	var stored model.User
	if err := db.First(&stored, "id=?", user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.CoverPath != nil || stored.AvatarPath == nil || *stored.AvatarPath != avatar {
		t.Fatal("clearing cover changed avatar")
	}
}
