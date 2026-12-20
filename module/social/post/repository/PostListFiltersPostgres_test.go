package repository_test

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	bookmarkController "Road-To-Destination-BE/module/social/bookmark/controller"
	bookmarkModel "Road-To-Destination-BE/module/social/bookmark/model"
	bookmarkRepository "Road-To-Destination-BE/module/social/bookmark/repository"
	bookmarkService "Road-To-Destination-BE/module/social/bookmark/service"
	feedController "Road-To-Destination-BE/module/social/feed/controller"
	feedRepository "Road-To-Destination-BE/module/social/feed/repository"
	feedService "Road-To-Destination-BE/module/social/feed/service"
	followModel "Road-To-Destination-BE/module/social/follow/model"
	"Road-To-Destination-BE/module/social/internal/common"
	postController "Road-To-Destination-BE/module/social/post/controller"
	"Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/model/response"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestPostListFiltersAcrossHTTPPostsFeedsAndBookmarks(t *testing.T) {
	db := integrationDatabase(t)
	author, viewer := integrationUser(t, db), integrationUser(t, db)
	trip := integrationTrip(author)
	location := tripModel.Location{Name: "Photo spot", Lat: 10, Lng: 106}
	if err := db.Create(&trip).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&location).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&followModel.UserFollow{FollowerID: viewer, FollowingID: author}).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(-time.Hour)
	posts := []model.Post{
		{Body: "common one"},
		{Body: "common two"},
		{Body: "location", LocationID: &location.ID},
		{Type: enum.PostTypeTrip, Body: "trip", TripID: &trip.ID, HasTripAttachment: true},
		{Type: enum.PostTypeTrip, Body: "both", TripID: &trip.ID, HasTripAttachment: true, LocationID: &location.ID},
		{Type: enum.PostTypeTrip, Body: "deleted trip placeholder", HasTripAttachment: true},
		{Body: "private location", LocationID: &location.ID},
		{Body: "", HasTripAttachment: true, DeletedAt: &now},
	}
	for i := range posts {
		posts[i].AuthorID = &author
		posts[i].Audience = enum.PostAudienceAuthenticated
		if i == 6 {
			posts[i].Audience = enum.PostAudiencePrivate
		}
		posts[i].ClientOperationID = uuid.New()
		posts[i].RequestHash = strings.Repeat("a", 64)
		posts[i].Revision = 1
		posts[i].CreatedAt = now.Add(time.Duration(i) * time.Second)
		if err := db.Create(&posts[i]).Error; err != nil {
			t.Fatal(err)
		}
		saved := bookmarkModel.PostBookmark{UserID: viewer, PostID: posts[i].ID}
		saved.CreatedAt = posts[i].CreatedAt
		if err := db.Create(&saved).Error; err != nil {
			t.Fatal(err)
		}
	}
	codec, err := common.NewCursorCodec([]byte(strings.Repeat("f", 32)))
	if err != nil {
		t.Fatal(err)
	}
	feeds := feedRepository.NewFeedRepository(db, postMediaReads)
	saved := bookmarkRepository.NewBookmarkRepository(db, postMediaReads)
	postCtrl := postController.NewPostController(postMediaService(t, db), nil, nil)
	feedCtrl := feedController.NewFeedController(feedService.NewFeedService(feeds, codec), nil)
	savedCtrl := bookmarkController.NewBookmarkController(bookmarkService.NewBookmarkService(saved, saved, codec), nil, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("currentUser", (&authModel.User{Base: utils.Base{ID: viewer}}).AuthIdentity())
	})
	router.GET("/posts", postCtrl.HandleListPosts())
	router.GET("/feed", feedCtrl.HandleListFeed())
	router.GET("/me/bookmarks", savedCtrl.HandleListBookmarks())
	read := func(path string, status int) response.PostListResponse {
		t.Helper()
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest("GET", path, nil))
		if recorder.Code != status {
			t.Fatalf("%s: HTTP %d, want %d: %s", path, recorder.Code, status, recorder.Body.String())
		}
		var page response.PostListResponse
		if status == 200 {
			if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	for _, path := range []string{"/posts", "/feed?mode=explore", "/feed?mode=home", "/me/bookmarks"} {
		t.Run(path, func(t *testing.T) {
			separator := "?"
			if strings.Contains(path, "?") {
				separator = "&"
			}
			for _, tc := range []struct {
				filter  string
				indexes []int
			}{
				{"", []int{0, 1, 2, 3, 4, 5}},
				{"&type=normal", []int{0, 1, 2}},
				{"&type=trip", []int{3, 4, 5}},
			} {
				base := path + separator + "limit=1" + tc.filter
				seen := map[uuid.UUID]bool{}
				cursor := ""
				for pages := 0; ; pages++ {
					if pages > len(posts) {
						t.Fatal("pagination did not finish")
					}
					page := read(base+cursor, 200)
					for _, post := range page.Items {
						if seen[post.ID] {
							t.Fatal("duplicate post across pages")
						}
						seen[post.ID] = true
					}
					if !page.HasMore {
						break
					}
					if len(page.Items) != 1 || page.NextCursor == "" {
						t.Fatal("filter was not applied before pagination")
					}
					cursor = "&cursor=" + url.QueryEscape(page.NextCursor)
				}
				if len(seen) != len(tc.indexes) {
					t.Fatalf("%s%s returned %d posts, want %d", path, tc.filter, len(seen), len(tc.indexes))
				}
				for _, index := range tc.indexes {
					if !seen[posts[index].ID] {
						t.Fatalf("missing %q", posts[index].Body)
					}
				}
			}
			for _, invalid := range []string{"type=", "type=other", "type=normal&type=trip"} {
				read(path+separator+invalid, 400)
			}
			page := read(path+separator+"type=normal&limit=1", 200)
			read(path+separator+"type=trip&limit=1&cursor="+url.QueryEscape(page.NextCursor), 400)
			read(path+separator+"limit=1&cursor="+url.QueryEscape(page.NextCursor), 400)
		})
	}
	for _, tc := range []struct {
		query string
		count int
	}{
		{"locationId=" + location.ID.String(), 2},
		{"locationId=" + location.ID.String() + "&type=trip", 1},
		{"locationId=" + location.ID.String() + "&type=normal", 1},
		{"tripId=" + trip.ID.String() + "&type=trip", 2},
		{"tripId=" + trip.ID.String() + "&type=normal", 0},
		{"authorId=" + author.String() + "&type=normal", 3},
	} {
		if page := read("/posts?"+tc.query, 200); len(page.Items) != tc.count {
			t.Fatalf("%s returned %d posts, want %d", tc.query, len(page.Items), tc.count)
		}
	}
	read("/posts?locationId=invalid", 400)
	read("/posts?locationId="+location.ID.String()+"&locationId="+location.ID.String(), 400)
	page := read("/posts?locationId="+location.ID.String()+"&limit=1", 200)
	read("/posts?locationId="+uuid.NewString()+"&limit=1&cursor="+url.QueryEscape(page.NextCursor), 400)
}
