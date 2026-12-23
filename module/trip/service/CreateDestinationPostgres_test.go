package service_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/trip/controller"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/customValidator"
	"Road-To-Destination-BE/utils/enum"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func TestPlanningDestinationCreationHTTPAndRollback(t *testing.T) {
	db := planningPostgres(t)
	owner, member, outsider := planningUser(t, db), planningUser(t, db), planningUser(t, db)
	tripID := planningTestTrip(t, db, owner)
	if err := db.Create(&model.TripMember{TripID: tripID, UserID: member, Role: enum.TripRoleMember, Status: enum.MembershipActive}).Error; err != nil {
		t.Fatal(err)
	}
	location := model.Location{Name: "Catalog", Lat: 10, Lng: 106}
	if err := db.Create(&location).Error; err != nil {
		t.Fatal(err)
	}
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { client.Close() })
	cache := middleware.NewResponseCache(client)
	validation := validator.New()
	customValidator.ValidatorRegistrar(validation)
	ctrl := controller.NewTripController(db, client, validation, nil, cache, nil, nil, nil)
	actor := member
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if actor != uuid.Nil {
			c.Set("currentUser", (&authModel.User{Base: utils.Base{ID: actor}}).AuthIdentity())
		}
		c.Next()
	})
	router.POST("/planning/destination", cache.MarkChanged(), ctrl.HandleCreateDestination())
	router.POST("/planning/fork/:locationId", cache.MarkChanged(), ctrl.HandleForkLocation())
	post := func(path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != status {
			t.Fatalf("POST %s body=%s: status=%d want=%d response=%s", path, body, out.Code, status, out.Body.String())
		}
		return out
	}
	draftKey := "resp:draft:" + tripID.String()
	server.Set(draftKey, "stale draft")
	body := fmt.Sprintf(`{"tripId":%q,"name":"Map pin","lat":0,"lng":0,"stayOverTime":15}`, tripID)
	out := post("/planning/destination", body, 201)
	var created response.CreateDestinationResponse
	if err := json.Unmarshal(out.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	svc := postgresPlanningService(db, nil)
	pin, err := svc.GetDestination(t.Context(), member, created.DestinationId)
	if err != nil || pin.LocationID != nil || pin.CreatedByUserID == nil || *pin.CreatedByUserID != member || pin.Status != enum.Editing || pin.StayOverTime != 15 {
		t.Fatalf("custom pin=%+v err=%v", pin, err)
	}
	if value, err := server.Get(draftKey); err != nil || value != "changed" {
		t.Fatalf("draft cache=%q err=%v", value, err)
	}
	server.Set(draftKey, "stale again")
	post("/planning/fork/"+location.ID.String(), fmt.Sprintf(`{"tripId":%q}`, tripID), 201)
	if value, err := server.Get(draftKey); err != nil || value != "changed" {
		t.Fatalf("fork draft cache=%q err=%v", value, err)
	}
	trip, err := repository.NewTripBranchRepository(db).FindTripWithBranches(t.Context(), tripID)
	if err != nil {
		t.Fatal(err)
	}
	if len(trip.Branches) != 1 || !trip.Branches[0].IsDraft || len(trip.Branches[0].Stops) != 2 {
		t.Fatalf("created pins missing from draft: %+v", trip.Branches)
	}
	for _, bad := range []string{
		`{"name":"pin","lat":0,"lng":0}`,
		fmt.Sprintf(`{"tripId":%q,"name":"pin","lat":0}`, tripID),
		fmt.Sprintf(`{"tripId":%q,"name":"pin","lat":null,"lng":0}`, tripID),
		fmt.Sprintf(`{"tripId":%q,"name":"pin","lat":91,"lng":0}`, tripID),
		fmt.Sprintf(`{"tripId":%q,"name":"pin","lat":0,"lng":181}`, tripID),
		fmt.Sprintf(`{"tripId":%q,"name":"  ","lat":0,"lng":0}`, tripID),
		fmt.Sprintf(`{"tripId":%q,"name":"pin","lat":0,"lng":0,"stayOverTime":-1}`, tripID),
	} {
		post("/planning/destination", bad, 400)
	}
	actor = outsider
	post("/planning/destination", body, 403)
	post("/planning/fork/"+location.ID.String(), fmt.Sprintf(`{"tripId":%q}`, tripID), 403)
	actor = uuid.Nil
	post("/planning/destination", body, 401)
	actor = member
	// A missing draft fails after pin insertion, so the transaction must undo it.
	brokenTrip := planningTestTrip(t, db, owner)
	if err := db.Where("trip_id = ? AND is_draft", brokenTrip).Delete(&model.TripBranch{}).Error; err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := db.Model(&model.Destination{}).Count(&before).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDestination(t.Context(), owner, request.CreateDestinationRequest{TripID: brokenTrip, Name: "rollback", Lat: new(10.0), Lng: new(106.0)}); !errors.Is(err, repository.ErrBranchNotFound) {
		t.Fatalf("custom rollback: %v", err)
	}
	if _, err := svc.ForkLocation(t.Context(), owner, location.ID, request.ForkLocationRequest{TripID: &brokenTrip}); !errors.Is(err, repository.ErrBranchNotFound) {
		t.Fatalf("fork rollback: %v", err)
	}
	var after int64
	if err := db.Model(&model.Destination{}).Count(&after).Error; err != nil || before != after {
		t.Fatalf("orphan pins after failed draft: before=%d after=%d err=%v", before, after, err)
	}
}
