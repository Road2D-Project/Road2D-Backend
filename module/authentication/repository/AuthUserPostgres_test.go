package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/authentication/model"
	"gorm.io/gorm"
)

func TestAuthLookupSelectsIdentityWithoutCredentialsOrProfile(t *testing.T) {
	db := testutil.Postgres(t)
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatal(err)
	}
	user := model.User{Username: "auth-user", Email: "private@example.test", Password: "private-hash", Bio: "private biography", VehicleNote: "private license plate", SessionVersion: 3}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	var selections []string
	if err := db.Callback().Query().Before("gorm:query").Register("capture_auth_selection", func(tx *gorm.DB) { selections = append(selections, tx.Statement.Selects...) }); err != nil {
		t.Fatal(err)
	}
	identity, err := NewUserRepository(db).FindAuthUserByUsername(t.Context(), user.Username)
	if err != nil || identity.ID != user.ID || identity.Username != user.Username || identity.SessionVersion != 3 {
		t.Fatalf("auth identity: %+v, %v", identity, err)
	}
	selected := strings.Join(selections, ",")
	if strings.Contains(selected, "*") || !strings.Contains(selected, "session_version") || strings.Contains(selected, "password") || strings.Contains(selected, "bio") || strings.Contains(selected, "email") {
		t.Fatalf("broad auth query: %s", selected)
	}
	raw, err := json.Marshal(identity)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{user.Password, user.Email, user.Bio, user.VehicleNote} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("auth identity retained %q", private)
		}
	}
	if err := db.Model(&user).Update("session_version", 4).Error; err != nil {
		t.Fatal(err)
	}
	current, err := NewUserRepository(db).FindAuthUserByUsername(t.Context(), user.Username)
	if err != nil || current.SessionVersion != 4 {
		t.Fatalf("auth ignored current session version: %+v, %v", current, err)
	}
}
