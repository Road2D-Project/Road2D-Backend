package social_test

import (
	"encoding/json"
	"reflect"
	"sync"
	"testing"

	bookmarkModel "Road-To-Destination-BE/module/social/bookmark/model"
	commentModel "Road-To-Destination-BE/module/social/comment/model"
	followModel "Road-To-Destination-BE/module/social/follow/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	reactionModel "Road-To-Destination-BE/module/social/reaction/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"gorm.io/gorm/schema"
)

func TestSocialUniqueIndexesAllowMultiplePostsAndInteractions(t *testing.T) {
	cases := []struct {
		record any
		fields []string
	}{
		{&postModel.Post{}, []string{"author_id", "client_operation_id"}},
		{&commentModel.PostComment{}, []string{"author_id", "client_operation_id"}},
		{&reactionModel.PostReaction{}, []string{"post_id", "user_id"}},
		{&bookmarkModel.PostBookmark{}, []string{"post_id", "user_id"}},
		{&followModel.UserFollow{}, []string{"follower_id", "following_id"}},
	}
	for _, tc := range cases {
		parsed, err := schema.Parse(tc.record, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		t.Run(parsed.Table, func(t *testing.T) {
			found := false
			for _, index := range parsed.ParseIndexes() {
				if index.Class != "UNIQUE" {
					continue
				}
				var fields []string
				for _, field := range index.Fields {
					fields = append(fields, field.DBName)
				}
				if len(fields) == 1 {
					t.Fatalf("unique %s would restrict multiple records for %s", index.Name, fields[0])
				}
				if reflect.DeepEqual(fields, tc.fields) {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing composite uniqueness for %v", tc.fields)
			}
		})
	}
}

func TestSocialOwnershipConstraintsPreservePostsAndCascadeEdges(t *testing.T) {
	cases := []struct {
		record   any
		relation string
		key      string
		target   string
		onDelete string
	}{
		{&postModel.Post{}, "Author", "author_id", "users", "SET NULL"},
		{&postModel.Post{}, "Trip", "trip_id", "trips", "SET NULL"},
		{&postModel.Post{}, "Location", "location_id", "locations", "SET NULL"},
		{&commentModel.PostComment{}, "Post", "post_id", "posts", "CASCADE"},
		{&commentModel.PostComment{}, "Author", "author_id", "users", "SET NULL"},
		{&reactionModel.PostReaction{}, "Post", "post_id", "posts", "CASCADE"},
		{&reactionModel.PostReaction{}, "User", "user_id", "users", "CASCADE"},
		{&bookmarkModel.PostBookmark{}, "Post", "post_id", "posts", "CASCADE"},
		{&bookmarkModel.PostBookmark{}, "User", "user_id", "users", "CASCADE"},
		{&followModel.UserFollow{}, "Follower", "follower_id", "users", "CASCADE"},
		{&followModel.UserFollow{}, "Following", "following_id", "users", "CASCADE"},
	}
	for _, tc := range cases {
		parsed, err := schema.Parse(tc.record, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		t.Run(parsed.Table+"/"+tc.relation, func(t *testing.T) {
			relation := parsed.Relationships.Relations[tc.relation]
			if relation == nil {
				t.Fatal("missing ownership relation")
			}
			constraint := relation.ParseConstraint()
			if constraint == nil || constraint.ReferenceSchema.Table != tc.target || constraint.OnDelete != tc.onDelete {
				t.Fatalf("unexpected ownership/deletion constraint: %+v", constraint)
			}
			if len(constraint.ForeignKeys) != 1 || constraint.ForeignKeys[0].DBName != tc.key {
				t.Fatalf("ownership FK must use %s", tc.key)
			}
		})
	}
}

func TestSocialTombstonesRemainAvailableForExplicitRepositoryQueries(t *testing.T) {
	for _, record := range []any{&postModel.Post{}, &commentModel.PostComment{}} {
		parsed, err := schema.Parse(record, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		if len(parsed.DeleteClauses) != 0 || len(parsed.QueryClauses) != 0 {
			t.Fatalf("%s must not silently hide tombstones with GORM soft-delete scopes", parsed.Table)
		}
	}
}

func TestPostJSONExcludesUnauthorizedTripAndRetryMetadata(t *testing.T) {
	tripID := uuid.New()
	post := postModel.Post{
		Audience:          enum.PostAudiencePrivate,
		TripID:            &tripID,
		HasTripAttachment: true,
		ClientOperationID: uuid.New(),
		RequestHash:       "internal-retry-hash",
	}
	encoded, err := json.Marshal(post)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"tripId", "trip", "Trip", "hasTripAttachment", "clientOperationId", "requestHash"} {
		if _, exists := fields[key]; exists {
			t.Fatalf("post JSON exposed %s before authorized DTO mapping", key)
		}
	}
	if string(fields["audience"]) != `"private"` {
		t.Fatalf("audience JSON must use its named value, got %s", fields["audience"])
	}
	if _, err := enum.PostAudienceString("friends"); err == nil {
		t.Fatal("friendship must not add an unsupported post audience")
	}
}
