package configuration_test

import (
	"Road-To-Destination-BE/module/share/configuration"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestPostPublishingMigrationBackfillsTypesOnceAndPreservesExplicitTypes(t *testing.T) {
	db := socialDatabase(t)
	author := socialUser(t, db)
	rows := []postModel.Post{
		{AuthorID: &author, Audience: enum.PostAudienceAuthenticated, Body: "ordinary"},
		{AuthorID: &author, Audience: enum.PostAudienceAuthenticated, Body: "legacy unavailable trip", HasTripAttachment: true},
	}
	for i := range rows {
		rows[i].ClientOperationID = uuid.New()
		rows[i].RequestHash = strings.Repeat("a", 64)
		rows[i].Revision = 4
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec("ALTER TABLE posts DROP COLUMN type CASCADE").Error; err != nil {
		t.Fatal(err)
	}
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	var first, second postModel.Post
	if err := db.First(&first, "id=?", rows[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&second, "id=?", rows[1].ID).Error; err != nil {
		t.Fatal(err)
	}
	if first.Type != enum.PostTypeNormal || second.Type != enum.PostTypeTrip || first.Revision != 4 || second.Body != rows[1].Body {
		t.Fatal("legacy type backfill changed data or used the wrong classification")
	}
	if err := db.Model(&first).Update("type", enum.PostTypeTrip).Error; err != nil {
		t.Fatal(err)
	}
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&first, "id=?", first.ID).Error; err != nil || first.Type != enum.PostTypeTrip {
		t.Fatal("migration re-inferred an explicit type")
	}
	for _, index := range []string{"idx_post_type_published", "idx_post_archive_author"} {
		if !db.Migrator().HasIndex("posts", index) {
			t.Fatalf("missing index %s", index)
		}
	}
}
