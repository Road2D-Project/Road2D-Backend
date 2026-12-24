package repository_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"Road-To-Destination-BE/middleware"
	assetModel "Road-To-Destination-BE/module/asset/model"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/social"
	bookmarkModel "Road-To-Destination-BE/module/social/bookmark/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	postResponse "Road-To-Destination-BE/module/social/post/model/response"
	ratingModel "Road-To-Destination-BE/module/social/rating/model"
	tripController "Road-To-Destination-BE/module/trip/controller"
	tripModel "Road-To-Destination-BE/module/trip/model"
	tripRepo "Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type publishingFixture struct {
	db     *gorm.DB
	router *gin.Engine
	users  []authModel.User
	tokens []string
}

func newPublishingFixture(t *testing.T) *publishingFixture {
	t.Helper()
	t.Setenv("SECRET_JWT", "publishing-test-secret-01234567890123456789")
	f := &publishingFixture{db: integrationDatabase(t), router: gin.New()}
	for range 3 {
		user := authModel.User{Username: uuid.NewString(), Email: uuid.NewString() + "@example.test", Password: "private-hash", SessionVersion: 1}
		if err := f.db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		token, err := authService.CreateToken(&user)
		if err != nil {
			t.Fatal(err)
		}
		f.users = append(f.users, user)
		f.tokens = append(f.tokens, token)
	}
	auth := middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(f.db))
	module, err := social.NewSocialModule(f.db, auth, []byte(strings.Repeat("z", 32)), nil, postMediaSigner{})
	if err != nil {
		t.Fatal(err)
	}
	module.RegisterRoutes(f.router.Group("/v1"))
	trips := tripController.NewTripController(f.db, nil, nil, auth, nil, nil, nil, nil)
	f.router.GET("/v1/trips/:tripId", auth.RequireAuth(), trips.HandleGetTrip())
	return f
}
func (f *publishingFixture) trip(t *testing.T) tripModel.Trip {
	t.Helper()
	start := time.Now().UTC().Add(24 * time.Hour)
	trip := integrationTrip(f.users[0].ID)
	trip.MemberLimit = 3
	trip.TotalDistance = 42
	trip.StartTime = &start
	trip.Note = "trip-only private presentation note"
	rows := []tripModel.TripMember{
		{UserID: f.users[0].ID, Role: enum.TripRoleLeader, Status: enum.MembershipActive, Nickname: "leader"},
		{UserID: f.users[1].ID, Role: enum.TripRoleMember, Status: enum.MembershipActive, Nickname: "member"},
	}
	main := &tripModel.InitialMainBranch{Destinations: []tripModel.Destination{
		{Name: "Origin", Lat: 10, Lng: 106, Status: enum.Editing},
		{Name: "Middle", Lat: 11, Lng: 107, Status: enum.Editing},
		{Name: "Finish", Lat: 12, Lng: 108, Status: enum.Editing},
	}}
	for i := range main.Destinations {
		main.Destinations[i].ID = uuid.New()
	}
	main.Travels = []tripModel.Travel{
		{FromDestinationID: main.Destinations[0].ID, ToDestinationID: main.Destinations[1].ID, Vehicle: enum.BIKE, DistanceM: 20},
		{FromDestinationID: main.Destinations[1].ID, ToDestinationID: main.Destinations[2].ID, Vehicle: enum.BIKE, DistanceM: 22},
	}
	if err := tripRepo.NewTripRepository(f.db).CreateTripWithMembers(t.Context(), &trip, rows, main); err != nil {
		t.Fatal(err)
	}
	return trip
}
func (f *publishingFixture) request(ctx context.Context, actor int, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	if actor >= 0 {
		req.Header.Set("Authorization", "Bearer "+f.tokens[actor])
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}
func (f *publishingFixture) send(t *testing.T, actor int, method, path, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	w := f.request(t.Context(), actor, method, path, body)
	if w.Code != want {
		t.Fatalf("%s %s: HTTP %d want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}
func (f *publishingFixture) create(t *testing.T, extra map[string]any) postResponse.PostResponse {
	t.Helper()
	extra["clientOperationId"] = uuid.NewString()
	extra["audience"] = "authenticated"
	body, err := json.Marshal(extra)
	if err != nil {
		t.Fatal(err)
	}
	w := f.send(t, 0, "POST", "/posts", string(body), 201)
	var post postResponse.PostResponse
	if err := json.Unmarshal(w.Body.Bytes(), &post); err != nil {
		t.Fatal(err)
	}
	return post
}
func (f *publishingFixture) read(t *testing.T, actor int, id uuid.UUID) postResponse.PostResponse {
	t.Helper()
	w := f.send(t, actor, "GET", "/posts/"+id.String(), "", 200)
	var post postResponse.PostResponse
	if err := json.Unmarshal(w.Body.Bytes(), &post); err != nil {
		t.Fatal(err)
	}
	return post
}
func (f *publishingFixture) patch(t *testing.T, id uuid.UUID, revision int64, fields map[string]any) postResponse.PostResponse {
	t.Helper()
	fields["expectedRevision"] = revision
	b, _ := json.Marshal(fields)
	w := f.send(t, 0, "PATCH", "/posts/"+id.String(), string(b), 200)
	var post postResponse.PostResponse
	if err := json.Unmarshal(w.Body.Bytes(), &post); err != nil {
		t.Fatal(err)
	}
	return post
}

func TestAvailableTripFilterRunsBeforePagination(t *testing.T) {
	f := newPublishingFixture(t)
	visible := f.trip(t)
	hidden := f.trip(t)
	wanted := f.create(t, map[string]any{"type": "trip", "tripId": visible.ID})
	f.create(t, map[string]any{"type": "trip", "tripId": hidden.ID})
	if err := f.db.Model(&tripModel.Trip{}).Where("id=?", hidden.ID).Update("visibility", false).Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/feed?mode=explore&type=trip&available=true&limit=1", "/posts?type=trip&available=true&limit=1"} {
		w := f.send(t, 2, "GET", path, "", 200)
		var out postResponse.PostListResponse
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Items) != 1 || out.Items[0].ID != wanted.ID || out.HasMore {
			t.Fatalf("%s: %s", path, w.Body.String())
		}
	}
}

func TestPublishingHTTPExplicitTypesWhitelistedCardAndMainEndpoints(t *testing.T) {
	f := newPublishingFixture(t)
	trip := f.trip(t)
	// An older open subbranch and a populated draft must not supply endpoints.
	var main tripModel.TripBranch
	if err := f.db.Where("trip_id=? AND NOT is_draft", trip.ID).First(&main).Error; err != nil {
		t.Fatal(err)
	}
	var start tripModel.BranchDestination
	if err := f.db.Where("trip_branch_id=?", main.ID).Order("order_in_branch").First(&start).Error; err != nil {
		t.Fatal(err)
	}
	tail := tripModel.Destination{Name: "Subbranch-only finish", Lat: 20, Lng: 110, Status: enum.Editing}
	if err := f.db.Create(&tail).Error; err != nil {
		t.Fatal(err)
	}
	sub := tripModel.TripBranch{TripID: trip.ID, SplitFromDestinationID: &start.DestinationID}
	sub.CreatedAt = time.Now().Add(-365 * 24 * time.Hour)
	if err := f.db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	for i, id := range []uuid.UUID{start.DestinationID, tail.ID} {
		if err := f.db.Create(&tripModel.BranchDestination{TripBranchID: sub.ID, DestinationID: id, OrderInBranch: i}).Error; err != nil {
			t.Fatal(err)
		}
	}
	var draft tripModel.TripBranch
	if err := f.db.Where("trip_id=? AND is_draft", trip.ID).First(&draft).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&tripModel.BranchDestination{TripBranchID: draft.ID, DestinationID: tail.ID, OrderInBranch: 0}).Error; err != nil {
		t.Fatal(err)
	}
	normal := f.create(t, map[string]any{"type": "normal", "body": "A thread"})
	if normal.Type != enum.PostTypeNormal || normal.TripAttachment != nil {
		t.Fatal("ordinary post was inferred as another type")
	}
	post := f.create(t, map[string]any{"type": "trip", "tripId": trip.ID, "tripDisplayFields": []string{"totalDistance", "routeEndpoints"}})
	w := f.send(t, 2, "GET", "/posts/"+post.ID.String(), "", 200)
	var out map[string]json.RawMessage
	json.Unmarshal(w.Body.Bytes(), &out)
	var card map[string]json.RawMessage
	json.Unmarshal(out["tripAttachment"], &card)
	for _, field := range []string{"status", "startTime", "endTime", "note", "visibility", "tripType", "ownerId", "myRole", "canRequestJoin"} {
		if _, present := card[field]; present {
			t.Fatalf("card exposed hidden field %s: %s", field, w.Body.String())
		}
	}
	got := f.read(t, 2, post.ID)
	if got.TripAttachment.TotalDistance == nil || *got.TripAttachment.TotalDistance != 42 || got.TripAttachment.Origin == nil || got.TripAttachment.Origin.Name != "Origin" || got.TripAttachment.Destination.Name != "Finish" {
		t.Fatalf("wrong main endpoints/card: %+v", got.TripAttachment)
	}
	detail := f.send(t, 2, "GET", "/trips/"+trip.ID.String(), "", 200)
	if !strings.Contains(detail.Body.String(), `"origin"`) || !strings.Contains(detail.Body.String(), `"Origin"`) || !strings.Contains(detail.Body.String(), `"Finish"`) {
		t.Fatalf("trip detail lacks main endpoints: %s", detail.Body.String())
	}
	for _, payload := range []string{
		`{"type":"unknown","body":"x"}`, `{"type":"trip","body":"missing trip"}`,
		fmt.Sprintf(`{"type":"normal","tripId":"%s","body":"x"}`, trip.ID),
		fmt.Sprintf(`{"type":"trip","tripId":"%s","tripDisplayFields":["visibility"]}`, trip.ID),
		fmt.Sprintf(`{"type":"trip","tripId":"%s","tripDisplayFields":["status","status"]}`, trip.ID),
		fmt.Sprintf(`{"type":"recruitment","tripId":"%s"}`, trip.ID),
	} {
		var fields map[string]any
		json.Unmarshal([]byte(payload), &fields)
		fields["clientOperationId"] = uuid.NewString()
		fields["audience"] = "authenticated"
		b, _ := json.Marshal(fields)
		f.send(t, 0, "POST", "/posts", string(b), 400)
	}
	f.send(t, -1, "POST", "/posts", `{"type":"normal","body":"x"}`, 401)
	hidden := f.patch(t, post.ID, post.Revision, map[string]any{"tripDisplayFields": []string{}})
	if hidden.TripAttachment.TotalDistance != nil || hidden.TripAttachment.Origin != nil {
		t.Fatal("cleared card fields still exposed data")
	}
	other := f.trip(t)
	f.send(t, 0, "PATCH", "/posts/"+post.ID.String(), fmt.Sprintf(`{"expectedRevision":%d,"tripId":"%s"}`, hidden.Revision, other.ID), 400)
}

func TestPublishingHTTPRatingsArePerPostArchivePreservesAndDeleteRemoves(t *testing.T) {
	f := newPublishingFixture(t)
	trip := f.trip(t)
	post := f.create(t, map[string]any{"type": "trip", "tripId": trip.ID})
	path := "/posts/" + post.ID.String()
	rating := path + "/rating"
	f.send(t, 1, "PUT", rating, `{"score":5}`, 409)
	if err := f.db.Model(&trip).Update("status", enum.TripCompleted).Error; err != nil {
		t.Fatal(err)
	}
	f.send(t, 2, "PUT", rating, `{"score":5}`, 403)
	for _, body := range []string{`{"score":0}`, `{"score":6}`, `{"score":2.5}`, `{"score":"5"}`, `{"score":null}`, `{"score":5,"userId":"spoof"}`} {
		f.send(t, 1, "PUT", rating, body, 400)
	}
	f.send(t, 1, "PUT", rating, `{"score":5}`, 204)
	f.send(t, 0, "PUT", rating, `{"score":3}`, 204)
	got := f.read(t, 1, post.ID)
	if got.RatingCount != 2 || got.RatingAverage == nil || *got.RatingAverage != 4 || got.ViewerRating == nil || *got.ViewerRating != 5 || !got.CanRate {
		t.Fatalf("wrong rating aggregate: %+v", got)
	}
	f.send(t, 0, "PUT", rating, `{"score":1}`, 204)
	got = f.read(t, 2, post.ID)
	if got.RatingCount != 2 || *got.RatingAverage != 3 || got.ViewerRating != nil || got.CanRate {
		t.Fatal("rating update duplicated votes or leaked viewer state")
	}
	second := f.create(t, map[string]any{"type": "trip", "tripId": trip.ID})
	if second.RatingCount != 0 || second.RatingAverage != nil {
		t.Fatal("ratings leaked between posts about one trip")
	}
	archived := f.patch(t, post.ID, post.Revision, map[string]any{"archived": true})
	if !archived.Archived || archived.RatingCount != 2 {
		t.Fatal("archive erased ratings")
	}
	f.send(t, 2, "GET", path, "", 404)
	f.send(t, 0, "PUT", rating, `{"score":5}`, 409)
	restored := f.patch(t, post.ID, archived.Revision, map[string]any{"archived": false})
	if restored.Archived || restored.RatingCount != 2 {
		t.Fatal("restoring changed ratings")
	}
	f.send(t, 1, "DELETE", rating, "", 204)
	f.send(t, 1, "DELETE", rating, "", 204)
	if got = f.read(t, 0, post.ID); got.RatingCount != 1 || *got.RatingAverage != 1 {
		t.Fatal("remove did not preserve the other vote")
	}
	f.send(t, 0, "DELETE", path, "", 204)
	f.send(t, 0, "GET", path, "", 404)
	var count int64
	if err := f.db.Model(&ratingModel.PostRating{}).Where("post_id=?", post.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("deleted post retained ratings: %d %v", count, err)
	}
	if err := f.db.Model(&tripModel.Trip{}).Where("id=?", trip.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("deleting a post deleted its trip")
	}
}

func TestPublishingHTTPRecruitmentArchivesAcrossEveryReadSurface(t *testing.T) {
	f := newPublishingFixture(t)
	trip := f.trip(t)
	post := f.create(t, map[string]any{"type": "recruitment", "tripId": trip.ID, "recruitmentType": "passenger", "body": "Join us"})
	path := "/posts/" + post.ID.String()
	if err := f.db.Create(&bookmarkModel.PostBookmark{PostID: post.ID, UserID: f.users[2].ID}).Error; err != nil {
		t.Fatal(err)
	}
	f.send(t, 2, "GET", path, "", 200)
	checkHidden := func(reason string) {
		t.Helper()
		f.send(t, 2, "GET", path, "", 404)
		for _, list := range []string{"/posts?type=recruitment", "/feed?mode=explore&type=recruitment", "/me/bookmarks?type=recruitment"} {
			w := f.send(t, 2, "GET", list, "", 200)
			if strings.Contains(w.Body.String(), post.ID.String()) {
				t.Fatalf("archived post leaked via %s", list)
			}
		}
		own := f.read(t, 0, post.ID)
		if !own.Archived || own.ArchiveReason != reason {
			t.Fatalf("wrong archive state: %+v", own)
		}
		archive := f.send(t, 0, "GET", "/posts?archived=true", "", 200)
		if !strings.Contains(archive.Body.String(), post.ID.String()) {
			t.Fatal("author cannot manage archived post")
		}
	}
	manual := f.patch(t, post.ID, post.Revision, map[string]any{"archived": true})
	checkHidden("manual")
	post = f.patch(t, post.ID, manual.Revision, map[string]any{"archived": false})
	f.send(t, 2, "GET", path, "", 200)
	for _, status := range []enum.TripStatus{enum.TripLocked, enum.TripActive, enum.TripStay, enum.TripCompleted} {
		if err := f.db.Model(&trip).Update("status", status).Error; err != nil {
			t.Fatal(err)
		}
		checkHidden("trip_closed")
	}
	if err := f.db.Model(&trip).Update("status", enum.TripPlanning).Error; err != nil {
		t.Fatal(err)
	}
	third := tripModel.TripMember{TripID: trip.ID, UserID: f.users[2].ID, Role: enum.TripRoleMember, Status: enum.MembershipActive}
	if err := f.db.Create(&third).Error; err != nil {
		t.Fatal(err)
	}
	checkHidden("trip_full")
	if err := f.db.Model(&third).Update("status", enum.MembershipLeft).Error; err != nil {
		t.Fatal(err)
	}
	f.send(t, 2, "GET", path, "", 200)
	if err := f.db.Model(&trip).Update("visibility", false).Error; err != nil {
		t.Fatal(err)
	}
	checkHidden("trip_private")
	f.send(t, 2, "GET", "/posts?archived=true&authorId="+f.users[0].ID.String(), "", 403)
}

func TestPublishingTripDeleteTombstonesRelatedTripPostsAndRatingsAtomically(t *testing.T) {
	f := newPublishingFixture(t)
	trip := f.trip(t)
	plain := f.create(t, map[string]any{"body": "Keep this ordinary post"})
	recruit := f.create(t, map[string]any{"type": "recruitment", "tripId": trip.ID, "recruitmentType": "group"})
	image := confirmedPostAsset(t, f.db, f.users[0].ID)
	first := f.create(t, map[string]any{"type": "trip", "tripId": trip.ID, "assetIds": []uuid.UUID{image}})
	commentImage := confirmedPostAsset(t, f.db, f.users[0].ID)
	f.send(t, 0, "POST", "/posts/"+first.ID.String()+"/comments", fmt.Sprintf(`{"clientOperationId":"%s","body":"Picture","assetIds":["%s"]}`, uuid.NewString(), commentImage), 201)
	second := f.create(t, map[string]any{"type": "trip", "tripId": trip.ID})
	if err := f.db.Model(&trip).Update("status", enum.TripCompleted).Error; err != nil {
		t.Fatal(err)
	}
	f.send(t, 1, "PUT", "/posts/"+first.ID.String()+"/rating", `{"score":5}`, 204)
	f.send(t, 1, "PUT", "/posts/"+second.ID.String()+"/rating", `{"score":4}`, 204)
	// Fail after Social cleanup so the whole Trip + Post + rating operation must roll back.
	const callback = "test:reject-trip-delete"
	if err := f.db.Callback().Delete().Before("gorm:delete").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "trips" {
			tx.AddError(fmt.Errorf("injected trip delete failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	err := tripRepo.NewTripRepository(f.db).DeleteTrip(t.Context(), trip.ID)
	f.db.Callback().Delete().Remove(callback)
	if err == nil {
		t.Fatal("injected failure was ignored")
	}
	var media assetModel.MediaAsset
	if err := f.db.First(&media, "id=?", image).Error; err != nil || media.Status != enum.READY {
		t.Fatal("failed deletion retired a live asset")
	}
	if f.read(t, 1, first.ID).RatingCount != 1 {
		t.Fatal("failed trip deletion committed rating cleanup")
	}
	if err := tripRepo.NewTripRepository(f.db).DeleteTrip(t.Context(), trip.ID); err != nil {
		t.Fatal(err)
	}
	for _, assetID := range []uuid.UUID{image, commentImage} {
		media = assetModel.MediaAsset{}
		if err := f.db.First(&media, "id=?", assetID).Error; err != nil || media.Status != enum.DELETING {
			t.Fatalf("trip deletion did not retire media: %+v %v", media, err)
		}
	}
	for _, id := range []uuid.UUID{first.ID, second.ID} {
		f.send(t, 0, "GET", "/posts/"+id.String(), "", 404)
	}
	var count int64
	if err := f.db.Model(&ratingModel.PostRating{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("trip delete retained ratings: %d %v", count, err)
	}
	if got := f.patch(t, recruit.ID, recruit.Revision, map[string]any{"archived": true}); !got.Archived || got.ArchiveReason != "trip_unavailable" {
		t.Fatal("deleted trip recruitment remained available")
	}
	f.read(t, 2, plain.ID)
	var tombstones []postModel.Post
	if err := f.db.Where("id IN ?", []uuid.UUID{first.ID, second.ID}).Find(&tombstones).Error; err != nil || len(tombstones) != 2 {
		t.Fatal("deletion lost retry tombstones")
	}
	for _, post := range tombstones {
		if post.DeletedAt == nil || post.Body != "" || post.TripID != nil {
			t.Fatal("trip post was not removed")
		}
	}
}

func TestPublishingConcurrentRatingUpsertsDoNotDuplicateVotes(t *testing.T) {
	f := newPublishingFixture(t)
	trip := f.trip(t)
	post := f.create(t, map[string]any{"type": "trip", "tripId": trip.ID})
	if err := f.db.Model(&trip).Update("status", enum.TripCompleted).Error; err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	results := make(chan int, 6)
	for i := range 6 {
		wait.Go(func() {
			w := f.request(t.Context(), 1, "PUT", "/posts/"+post.ID.String()+"/rating", fmt.Sprintf(`{"score":%d}`, i%5+1))
			results <- w.Code
		})
	}
	wait.Wait()
	close(results)
	for code := range results {
		if code != 204 {
			t.Fatalf("concurrent rating failed: HTTP %d", code)
		}
	}
	got := f.read(t, 1, post.ID)
	if got.RatingCount != 1 {
		t.Fatalf("duplicate per-post votes: %d", got.RatingCount)
	}
}

func TestPublishingRatingAndTripDeletionSerializeWithoutOrphans(t *testing.T) {
	f := newPublishingFixture(t)
	trip := f.trip(t)
	post := f.create(t, map[string]any{"type": "trip", "tripId": trip.ID})
	if err := f.db.Model(&trip).Update("status", enum.TripCompleted).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	blocker := f.db.WithContext(ctx).Begin()
	defer blocker.Rollback()
	var locked string
	if err := blocker.Raw("SELECT id FROM trips WHERE id=? FOR UPDATE", trip.ID).Scan(&locked).Error; err != nil {
		t.Fatal(err)
	}
	var pid int
	if err := blocker.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	ratings := make(chan *httptest.ResponseRecorder, 1)
	deletions := make(chan error, 1)
	go func() { ratings <- f.request(ctx, 1, "PUT", "/posts/"+post.ID.String()+"/rating", `{"score":5}`) }()
	go func() { deletions <- tripRepo.NewTripRepository(f.db).DeleteTrip(ctx, trip.ID) }()
	var waiting int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		err := f.db.WithContext(ctx).Raw(`WITH RECURSIVE blocked AS (
   SELECT pid FROM pg_stat_activity WHERE ?=ANY(pg_blocking_pids(pid))
   UNION SELECT a.pid FROM pg_stat_activity a JOIN blocked b ON b.pid=ANY(pg_blocking_pids(a.pid))
  ) SELECT COUNT(*) FROM blocked`, pid).Scan(&waiting).Error
		if err != nil {
			blocker.Rollback()
			t.Fatal(err)
		}
		if waiting >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := blocker.Commit().Error; err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-deletions:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("trip deletion blocked")
	}
	select {
	case result := <-ratings:
		if result.Code != 204 && result.Code != 404 {
			t.Fatalf("concurrent rating: %d %s", result.Code, result.Body.String())
		}
	case <-ctx.Done():
		t.Fatal("rating remained blocked")
	}
	if waiting < 2 {
		t.Fatal("test did not synchronize both mutations at the trip lock")
	}
	var count int64
	if err := f.db.Model(&ratingModel.PostRating{}).Where("post_id=?", post.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("orphaned rating: %d %v", count, err)
	}
	f.send(t, 0, "GET", "/posts/"+post.ID.String(), "", 404)
}
