package configuration_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/internal/testutil"
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/share/configuration/version"
	bookmarkModel "Road-To-Destination-BE/module/social/bookmark/model"
	commentModel "Road-To-Destination-BE/module/social/comment/model"
	followModel "Road-To-Destination-BE/module/social/follow/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	reactionModel "Road-To-Destination-BE/module/social/reaction/model"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func socialDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func socialUser(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	user := authModel.User{Username: uuid.NewString(), Email: uuid.NewString() + "@example.test", Password: "test"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func socialPost(authorID uuid.UUID) postModel.Post {
	return postModel.Post{AuthorID: &authorID, Audience: enum.PostAudienceFollowers,
		Body: "A travel moment", ClientOperationID: uuid.New(), RequestHash: strings.Repeat("a", 64)}
}

func socialComment(postID, authorID uuid.UUID) commentModel.PostComment {
	return commentModel.PostComment{PostID: postID, AuthorID: &authorID, Body: "A comment",
		ClientOperationID: uuid.New(), RequestHash: strings.Repeat("b", 64)}
}

func TestSocialMigrationRerunsPreserveDataAndRepairConstraints(t *testing.T) {
	db := socialDatabase(t)
	authorID, followerID := socialUser(t, db), socialUser(t, db)
	post := socialPost(authorID)
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	root := socialComment(post.ID, authorID)
	if err := db.Create(&root).Error; err != nil {
		t.Fatal(err)
	}
	reply := socialComment(post.ID, followerID)
	reply.ParentCommentID = &root.ID
	records := []any{&reply, &reactionModel.PostReaction{PostID: post.ID, UserID: followerID, Kind: enum.PostReactionKindLike},
		&bookmarkModel.PostBookmark{PostID: post.ID, UserID: followerID},
		&followModel.UserFollow{FollowerID: followerID, FollowingID: authorID}}
	for _, record := range records {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&post).Update("revision", 7).Error; err != nil {
		t.Fatal(err)
	}
	var before postModel.Post
	if err := db.First(&before, "id = ?", post.ID).Error; err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`ALTER TABLE post_comments DROP CONSTRAINT fk_post_comment_parent`,
		`DROP INDEX idx_post_comment_post_id`,
		`DROP INDEX idx_post_explore_live`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Exercise both repair of a populated schema and a complete no-op rerun.
	for range 2 {
		if err := configuration.AutoMigrate(db); err != nil {
			t.Fatalf("repeat migration: %v", err)
		}
	}
	var persisted postModel.Post
	if err := db.First(&persisted, "id = ?", post.ID).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.Revision != 7 || persisted.Body != before.Body || persisted.ClientOperationID != before.ClientOperationID || !persisted.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("migration rewrote an existing post: %+v", persisted)
	}
	for table, want := range map[string]int64{"posts": 1, "post_comments": 2, "post_reactions": 1, "post_bookmarks": 1, "user_follows": 1} {
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil || count != want {
			t.Fatalf("%s count=%d want=%d err=%v", table, count, want, err)
		}
	}
	for table, names := range map[string][]string{
		"posts":          {"idx_post_author_live", "idx_post_explore_live", "idx_post_trip_live"},
		"post_comments":  {"idx_post_comment_post_id", "idx_post_comment_thread_live", "idx_post_comment_parent"},
		"post_bookmarks": {"idx_post_bookmark_timeline"},
		"user_follows":   {"idx_user_follow_following_timeline", "idx_user_follow_follower_timeline"},
	} {
		for _, name := range names {
			if !db.Migrator().HasIndex(table, name) {
				t.Fatalf("missing %s on %s after repair", name, table)
			}
		}
	}
	if !db.Migrator().HasConstraint("post_comments", "fk_post_comment_parent") {
		t.Fatal("same-post parent FK was not repaired")
	}
	if db.Migrator().HasTable("feeds") || db.Migrator().HasTable("post_media") || db.Migrator().HasTable("media_assets") {
		t.Fatal("Social migration created a deferred/query-only media or feed table")
	}
}

func TestSocialSchemaRejectsCrossPostRepliesAndPreservesReplyTombstones(t *testing.T) {
	db := socialDatabase(t)
	authorID := socialUser(t, db)
	post, other := socialPost(authorID), socialPost(authorID)
	for _, record := range []any{&post, &other} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	root := socialComment(post.ID, authorID)
	if err := db.Create(&root).Error; err != nil {
		t.Fatal(err)
	}
	crossReply := socialComment(other.ID, authorID)
	crossReply.ParentCommentID = &root.ID
	requireSQLState(t, db.Create(&crossReply).Error, "23503")
	selfReply := socialComment(post.ID, authorID)
	selfReply.ID = uuid.New()
	selfReply.ParentCommentID = &selfReply.ID
	requireSQLState(t, db.Create(&selfReply).Error, "23514")
	reply := socialComment(post.ID, authorID)
	reply.ParentCommentID = &root.ID
	if err := db.Create(&reply).Error; err != nil {
		t.Fatal(err)
	}
	requireSQLState(t, db.Delete(&root).Error, "23503")
	if err := db.Model(&root).Updates(map[string]any{"body": "", "deleted_at": time.Now(), "revision": 2}).Error; err != nil {
		t.Fatalf("root tombstone must retain its replies: %v", err)
	}
	if err := db.First(&reply, "id = ?", reply.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&post).Error; err != nil {
		t.Fatalf("post purge must remove the whole comment subtree: %v", err)
	}
	var count int64
	if err := db.Model(&commentModel.PostComment{}).Where("post_id = ?", post.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("post purge left %d comments: %v", count, err)
	}
}

func TestSocialMigrationInvalidExistingRepliesRollBackWithoutDeletingData(t *testing.T) {
	db := socialDatabase(t)
	authorID := socialUser(t, db)
	post, other := socialPost(authorID), socialPost(authorID)
	for _, record := range []any{&post, &other} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	root := socialComment(post.ID, authorID)
	if err := db.Create(&root).Error; err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`ALTER TABLE post_comments DROP CONSTRAINT fk_post_comment_parent`,
		`DROP INDEX idx_post_comment_post_id`,
		`DROP INDEX idx_post_explore_live`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	invalid := socialComment(other.ID, authorID)
	invalid.ParentCommentID = &root.ID
	if err := db.Create(&invalid).Error; err != nil {
		t.Fatal(err)
	}
	requireSQLState(t, version.V14_AddSocialFoundation(db), "23503")
	if db.Migrator().HasIndex("post_comments", "idx_post_comment_post_id") || db.Migrator().HasIndex("posts", "idx_post_explore_live") {
		t.Fatal("failed migration must roll back its new indexes")
	}
	var persisted commentModel.PostComment
	if err := db.First(&persisted, "id = ?", invalid.ID).Error; err != nil {
		t.Fatalf("invalid existing data must be reported, not deleted: %v", err)
	}
	if persisted.PostID != other.ID || persisted.ParentCommentID == nil || *persisted.ParentCommentID != root.ID {
		t.Fatal("failed migration silently rewrote an invalid reply")
	}
}

func TestSocialSchemaKeepsTripAttachmentsAndAuthoredContentOnParentDeletion(t *testing.T) {
	db := socialDatabase(t)
	tripID, ownerID := legacyChatTrip(t, db)
	authorID := socialUser(t, db)
	post := socialPost(authorID)
	post.Body, post.TripID, post.HasTripAttachment = "", &tripID, true
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	comment := socialComment(post.ID, authorID)
	if err := db.Create(&comment).Error; err != nil {
		t.Fatal(err)
	}
	for _, record := range []any{
		&reactionModel.PostReaction{PostID: post.ID, UserID: authorID, Kind: enum.PostReactionKindLike},
		&bookmarkModel.PostBookmark{PostID: post.ID, UserID: authorID},
		&followModel.UserFollow{FollowerID: authorID, FollowingID: ownerID},
		&followModel.UserFollow{FollowerID: ownerID, FollowingID: authorID},
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&tripModel.Trip{}, "id = ?", tripID).Error; err != nil {
		t.Fatal(err)
	}
	var persisted postModel.Post
	if err := db.First(&persisted, "id = ?", post.ID).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.TripID != nil || !persisted.HasTripAttachment {
		t.Fatal("trip deletion must retain the post with an unavailable attachment")
	}
	if err := db.Delete(&authModel.User{}, "id = ?", authorID).Error; err != nil {
		t.Fatal(err)
	}
	// Read into fresh values; NULL database fields must not reuse old pointers.
	persisted = postModel.Post{}
	var persistedComment commentModel.PostComment
	if err := db.First(&persisted, "id = ?", post.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&persistedComment, "id = ?", comment.ID).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.AuthorID != nil || persistedComment.AuthorID != nil {
		t.Fatal("author deletion must SET NULL rather than erase content")
	}
	for _, table := range []string{"post_reactions", "post_bookmarks", "user_follows"} {
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("author deletion left %d rows in %s: %v", count, table, err)
		}
	}
}

func TestSocialSchemaChecksAudienceContentAndRelationshipValues(t *testing.T) {
	db := socialDatabase(t)
	authorID := socialUser(t, db)
	post := socialPost(authorID)
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	for field, value := range map[string]any{
		"audience": "friends", "body": strings.Repeat("x", 5001), "revision": 0, "request_hash": "short",
	} {
		requireSQLState(t, db.Model(&post).Update(field, value).Error, "23514")
	}
	requireSQLState(t, db.Model(&post).Updates(map[string]any{"trip_id": uuid.New(), "has_trip_attachment": false}).Error, "23514")
	comment := socialComment(post.ID, authorID)
	comment.Body = " \n\t"
	requireSQLState(t, db.Create(&comment).Error, "23514")
	comment.Body = strings.Repeat("x", 2001)
	requireSQLState(t, db.Create(&comment).Error, "23514")
	requireSQLState(t, db.Exec(`INSERT INTO post_reactions (id, post_id, user_id, kind)
		VALUES (?, ?, ?, 'love')`, uuid.New(), post.ID, authorID).Error, "23514")
	requireSQLState(t, db.Create(&followModel.UserFollow{FollowerID: authorID, FollowingID: authorID}).Error, "23514")
}

func TestSocialSchemaConcurrentDuplicatesHaveOneWinner(t *testing.T) {
	db := socialDatabase(t)
	authorID, followerID := socialUser(t, db), socialUser(t, db)
	post, other := socialPost(authorID), socialPost(authorID)
	for _, record := range []any{&post, &other} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	operationID := uuid.New()
	firstPost, secondPost := socialPost(authorID), socialPost(authorID)
	firstPost.ClientOperationID, secondPost.ClientOperationID = operationID, operationID
	firstComment, secondComment := socialComment(post.ID, authorID), socialComment(other.ID, authorID)
	firstComment.ClientOperationID, secondComment.ClientOperationID = operationID, operationID
	cases := []struct {
		name    string
		records [2]any
	}{
		{"post retry", [2]any{&firstPost, &secondPost}},
		{"comment retry across posts", [2]any{&firstComment, &secondComment}},
		{"reaction", [2]any{&reactionModel.PostReaction{PostID: post.ID, UserID: followerID}, &reactionModel.PostReaction{PostID: post.ID, UserID: followerID}}},
		{"bookmark", [2]any{&bookmarkModel.PostBookmark{PostID: post.ID, UserID: followerID}, &bookmarkModel.PostBookmark{PostID: post.ID, UserID: followerID}}},
		{"follow", [2]any{&followModel.UserFollow{FollowerID: followerID, FollowingID: authorID}, &followModel.UserFollow{FollowerID: followerID, FollowingID: authorID}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, results := make(chan struct{}), make(chan error, 2)
			for _, record := range tc.records {
				go func() {
					<-start
					results <- db.Create(record).Error
				}()
			}
			close(start)
			var succeeded, conflicts int
			for range 2 {
				if err := <-results; err == nil {
					succeeded++
				} else {
					var pgErr *pgconn.PgError
					if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
						t.Fatalf("unexpected concurrent insert error: %v", err)
					}
					conflicts++
				}
			}
			if succeeded != 1 || conflicts != 1 {
				t.Fatalf("successes=%d conflicts=%d, want one of each", succeeded, conflicts)
			}
		})
	}
}
