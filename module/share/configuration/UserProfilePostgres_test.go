package configuration_test

import (
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/share/configuration"
	"github.com/google/uuid"
)

func TestUserProfileMigrationPreservesExistingAccountsAndProfileValues(t *testing.T) {
	db := testutil.Postgres(t)
	if err := db.Exec(`CREATE TABLE users (id uuid PRIMARY KEY,created_at timestamptz,updated_at timestamptz,username varchar(255) UNIQUE NOT NULL,email varchar(255) UNIQUE NOT NULL,password varchar(255) NOT NULL,session_version bigint NOT NULL DEFAULT 1,number_phone varchar(255) NOT NULL DEFAULT '',avatar_url text)`).Error; err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if err := db.Exec(`INSERT INTO users (id,username,email,password) VALUES (?,'legacy','legacy@example.test','legacy-hash')`, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	var user model.User
	if err := db.First(&user, "id=?", id).Error; err != nil {
		t.Fatal(err)
	}
	if user.DisplayName != "" || user.Bio != "" || user.VehicleName != "" || user.VehicleNote != "" || user.Username != "legacy" || user.Password != "legacy-hash" {
		t.Fatalf("migration changed legacy account: %+v", user)
	}
	if err := db.Model(&user).Updates(map[string]any{"display_name": "Tên hiển thị", "bio": "Giới thiệu", "vehicle_name": "Wave", "vehicle_note": "private"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&user, "id=?", id).Error; err != nil {
		t.Fatal(err)
	}
	if user.DisplayName != "Tên hiển thị" || user.Bio != "Giới thiệu" || user.VehicleName != "Wave" || user.VehicleNote != "private" {
		t.Fatal("rerunning migration erased profile values")
	}
}
