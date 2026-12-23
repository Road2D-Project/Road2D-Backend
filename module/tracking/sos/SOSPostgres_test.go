package sos_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/realtime"
	realtimeController "Road-To-Destination-BE/module/realtime/controller"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/share/outbox"
	"Road-To-Destination-BE/module/tracking"
	trackingModel "Road-To-Destination-BE/module/tracking/model"
	trackingRepo "Road-To-Destination-BE/module/tracking/repository"
	"Road-To-Destination-BE/module/tracking/sos"
	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"Road-To-Destination-BE/module/tracking/sos/model/response"
	"Road-To-Destination-BE/module/tracking/sos/repository"
	"Road-To-Destination-BE/module/tracking/sos/service"
	tripModel "Road-To-Destination-BE/module/trip/model"
	tripRepo "Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
)

type sosFixture struct {
	db      *gorm.DB
	router  *gin.Engine
	hub     *realtime.Hub
	module  *sos.Module
	records *repository.SOSRepository
	service *service.SOSService
	trip    tripModel.Trip
	users   []authModel.User
	tokens  []string
	server  *httptest.Server
}

type sosRoomAuthorizer struct{ db *gorm.DB }

func (a sosRoomAuthorizer) AuthorizeRoom(ctx context.Context, actor uuid.UUID, trip string) error {
	var count int64
	err := a.db.WithContext(ctx).Model(&tripModel.TripMember{}).Where("trip_id = ? AND user_id = ? AND status = ?", trip, actor, enum.MembershipActive).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return realtime.ErrNotMember
	}
	return nil
}

func newSOSFixture(t *testing.T) *sosFixture {
	t.Helper()
	t.Setenv("SECRET_JWT", "sos-integration-secret-012345678901234567890")
	f := &sosFixture{db: testutil.Postgres(t), router: gin.New()}
	if err := configuration.AutoMigrate(f.db); err != nil {
		t.Fatal(err)
	}
	options := realtime.DefaultRoomOptions()
	options.TickInterval = 20 * time.Millisecond
	hub, err := realtime.NewHubWithOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	f.hub = hub
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := f.hub.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	for range 3 {
		user := authModel.User{Username: uuid.NewString(), Email: uuid.NewString() + "@example.test", Password: "unused-hash", SessionVersion: 1}
		if err := f.db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		token, err := authService.CreateToken(&user)
		if err != nil {
			t.Fatal(err)
		}
		f.users, f.tokens = append(f.users, user), append(f.tokens, token)
	}
	f.trip = tripModel.Trip{OwnerID: f.users[0].ID, Name: "SOS ride", Status: enum.TripActive, MemberLimit: 5,
		InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "sos-test"}
	if err := tripRepo.NewTripRepository(f.db).CreateTripWithMembers(t.Context(), &f.trip, []tripModel.TripMember{
		{UserID: f.users[0].ID, Role: enum.TripRoleLeader, Status: enum.MembershipActive},
		{UserID: f.users[1].ID, Role: enum.TripRoleMember, Status: enum.MembershipActive},
	}, nil); err != nil {
		t.Fatal(err)
	}
	auth := middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(f.db))
	f.module = sos.NewSOSModule(f.db, auth, nil, f.hub, service.DefaultPolicy())
	f.records = repository.NewSOSRepository(f.db)
	f.service = service.NewSOSService(f.records.Transaction, f.records, service.DefaultPolicy())
	if err := f.hub.Mount("tracking", tracking.NewTrackingModuleWithRecovery(f.db, tracking.RecoveryDependencies{
		Checkpoints: trackingRepo.NewCheckpointRepository(f.db), SOS: f.module,
	})); err != nil {
		t.Fatal(err)
	}
	f.module.RegisterRoutes(f.router.Group("/v1"))
	realtimeController.NewLobbyController(auth, f.hub, sosRoomAuthorizer{db: f.db}).RegisterRoutes(f.router.Group("/v1"))
	f.server = httptest.NewServer(f.router)
	t.Cleanup(f.server.Close)
	return f
}

func (f *sosFixture) path() string { return "/v1/trips/" + f.trip.ID.String() + "/sos" }

func (f *sosFixture) send(t *testing.T, actor int, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if actor >= 0 {
		req.Header.Set("Authorization", "Bearer "+f.tokens[actor])
	}
	out := httptest.NewRecorder()
	f.router.ServeHTTP(out, req)
	if out.Code != status {
		t.Fatalf("%s %s: got=%d want=%d body=%s", method, path, out.Code, status, out.Body.String())
	}
	return out
}

func parseSOS(t *testing.T, out *httptest.ResponseRecorder) response.SOSResponse {
	t.Helper()
	var row response.SOSResponse
	if err := json.Unmarshal(out.Body.Bytes(), &row); err != nil {
		t.Fatal(err)
	}
	return row
}

func (f *sosFixture) create(t *testing.T, actor int, kind string, duration *int) response.SOSResponse {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"clientMessageId": uuid.NewString(), "sosType": kind, "durationSeconds": duration})
	return parseSOS(t, f.send(t, actor, "POST", f.path(), string(body), 201))
}

func (f *sosFixture) patch(t *testing.T, actor int, row response.SOSResponse, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	return f.send(t, actor, "PATCH", f.path()+"/"+row.ID.String(), body, status)
}

func (f *sosFixture) list(t *testing.T, query string) response.SOSListResponse {
	t.Helper()
	out := f.send(t, 1, "GET", f.path()+query, "", 200)
	var rows response.SOSListResponse
	if err := json.Unmarshal(out.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func (f *sosFixture) flush(t *testing.T) {
	t.Helper()
	dispatcher := outbox.NewDispatcher(outbox.NewRepository(f.db), f.module)
	for range 50 {
		n, err := dispatcher.ProcessBatch(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
	}
	t.Fatal("outbox failed to drain")
}

func (f *sosFixture) dial(t *testing.T, actor int) *websocket.Conn {
	t.Helper()
	header := http.Header{"Authorization": {"Bearer " + f.tokens[actor]}}
	url := "ws" + strings.TrimPrefix(f.server.URL, "http") + "/v1/realtime/rooms/" + f.trip.ID.String()
	conn, _, err := websocket.DefaultDialer.Dial(url, header)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readSOSEvent(t *testing.T, conn *websocket.Conn, kind string, target any) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var frame realtime.Envelope
		if err := conn.ReadJSON(&frame); err != nil {
			t.Fatalf("waiting for %s: %v", kind, err)
		}
		if frame.Type == kind {
			if err := json.Unmarshal(frame.Payload, target); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
}

func TestSOSHTTPDefaultsLifecycleHistoryAndPermissions(t *testing.T) {
	f := newSOSFixture(t)
	operation := uuid.NewString()
	body := fmt.Sprintf(`{"clientMessageId":%q,"sosType":"health","durationSeconds":null}`, operation)
	row := parseSOS(t, f.send(t, 1, "POST", f.path(), body, 201))
	if row.UserID != f.users[1].ID || row.Version != 1 || row.EndAt.Sub(row.StartAt) != 15*time.Minute || row.Status != model.StatusActive {
		t.Fatalf("default signal: %+v", row)
	}
	replay := parseSOS(t, f.send(t, 1, "POST", f.path(), body, 200))
	if replay.ID != row.ID || !replay.EndAt.Equal(row.EndAt) || replay.Version != 1 {
		t.Fatal("retry extended/replaced SOS")
	}
	f.send(t, 1, "POST", f.path(), strings.Replace(body, "health", "accident", 1), 409)
	f.send(t, 2, "POST", f.path(), body, 403)
	f.send(t, -1, "POST", f.path(), body, 401)
	f.send(t, 2, "GET", f.path(), "", 403)
	f.patch(t, 0, row, `{"action":"resolve","expectedVersion":1}`, 403)
	for _, bad := range []string{
		`{}`, `null`, `{"sosType":"unknown"}`, `{"sosType":"unsupported"}`,
		fmt.Sprintf(`{"clientMessageId":%q,"sosType":"health","userId":%q}`, uuid.NewString(), f.users[0].ID),
		fmt.Sprintf(`{"clientMessageId":%q,"sosType":"health","durationSeconds":0}`, uuid.NewString()),
		fmt.Sprintf(`{"clientMessageId":%q,"sosType":"health","durationSeconds":-1}`, uuid.NewString()),
		fmt.Sprintf(`{"clientMessageId":%q,"sosType":"health","durationSeconds":86401}`, uuid.NewString()),
		body + ` {}`,
	} {
		f.send(t, 1, "POST", f.path(), bad, 400)
	}
	row2 := parseSOS(t, f.patch(t, 1, row, `{"action":"extend","expectedVersion":1,"durationSeconds":60}`, 200))
	if row2.Version != 2 || !row2.EndAt.Equal(row.EndAt.Add(time.Minute)) {
		t.Fatalf("extension: %+v", row2)
	}
	f.patch(t, 1, row, `{"action":"extend","expectedVersion":1,"durationSeconds":60}`, 409)
	resolved := parseSOS(t, f.patch(t, 1, row2, `{"action":"resolve","expectedVersion":2}`, 200))
	if resolved.Status != model.StatusResolved || resolved.ClosedAt == nil || resolved.Version != 3 {
		t.Fatalf("resolve: %+v", resolved)
	}
	f.patch(t, 1, row2, `{"action":"resolve","expectedVersion":2}`, 200)
	old := f.create(t, 1, "breakdown", new(60))
	latest := f.create(t, 1, "accident", nil)
	if latest.Version != 5 || latest.EndAt.Sub(latest.StartAt) != 30*time.Minute {
		t.Fatalf("replacement version/default: %+v", latest)
	}
	if active := f.list(t, "?status=active"); len(active.Items) != 1 || active.Items[0].ID != latest.ID {
		t.Fatalf("active list: %+v", active)
	}
	if history := f.list(t, "?status=replaced"); len(history.Items) != 1 || history.Items[0].ID != old.ID {
		t.Fatalf("replacement history: %+v", history)
	}
	if history := f.list(t, "?status=resolved&limit=1&offset=0"); len(history.Items) != 1 || history.Items[0].ID != row.ID {
		t.Fatalf("resolved history: %+v", history)
	}
	for _, query := range []string{"?status=nope", "?limit=101", "?offset=-1", "?userId=x", "?status=active&status=expired"} {
		f.send(t, 1, "GET", f.path()+query, "", 400)
	}
	if err := f.db.Model(&model.SOS{}).Where("id = ?", latest.ID).Updates(map[string]any{"start_at": time.Now().Add(-time.Minute), "end_at": time.Now().Add(-time.Second)}).Error; err != nil {
		t.Fatal(err)
	}
	if active := f.list(t, "?status=active"); active.Items == nil || len(active.Items) != 0 {
		t.Fatalf("expired signal still active: %+v", active)
	}
	if expired := f.list(t, "?status=expired"); len(expired.Items) != 1 || expired.Items[0].Status != model.StatusExpired {
		t.Fatalf("expired history: %+v", expired)
	}
	f.patch(t, 1, latest, `{"action":"extend","expectedVersion":5}`, 409)
	newest := f.create(t, 1, "health", new(30))
	if newest.Version != 6 {
		t.Fatal("expired row prevented a new SOS")
	}
	if err := f.db.Model(&tripModel.Trip{}).Where("id = ?", f.trip.ID).Update("status", enum.TripCompleted).Error; err != nil {
		t.Fatal(err)
	}
	f.send(t, 1, "POST", f.path(), fmt.Sprintf(`{"clientMessageId":%q,"sosType":"health"}`, uuid.NewString()), 409)
	f.patch(t, 1, newest, `{"action":"extend","expectedVersion":6}`, 409)
	f.patch(t, 1, newest, `{"action":"resolve","expectedVersion":6}`, 200)
	f.send(t, 1, "POST", f.path(), body, 200) // An old operation remains replayable after completion.
}

func TestSOSOutboxFailureRollsBackReplacementAndExtension(t *testing.T) {
	f := newSOSFixture(t)
	row := f.create(t, 1, "breakdown", nil)
	injected := errors.New("injected SOS outbox failure")
	const callback = "sos_test_outbox_failure"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "outbox_events" {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Callback().Create().Remove(callback) })
	f.send(t, 1, "POST", f.path(), fmt.Sprintf(`{"clientMessageId":%q,"sosType":"accident"}`, uuid.NewString()), 503)
	f.patch(t, 1, row, `{"action":"extend","expectedVersion":1,"durationSeconds":60}`, 503)
	var saved model.SOS
	if err := f.db.First(&saved, "id = ?", row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.ClosedAt != nil || saved.Version != 1 || !saved.EndAt.Equal(row.EndAt) {
		t.Fatalf("failed transaction leaked state: %+v", saved)
	}
	for _, record := range []any{&model.SOS{}, &outbox.Event{}} {
		var count int64
		if err := f.db.Model(record).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("failed operation leaked row: count=%d err=%v", count, err)
		}
	}
}

func TestSOSConcurrentRetriesAndReplacementsKeepOneOpenSignal(t *testing.T) {
	f := newSOSFixture(t)
	operation := uuid.New()
	run := func(same bool) {
		t.Helper()
		var group sync.WaitGroup
		failures := make(chan error, 6)
		for range 6 {
			group.Go(func() {
				id := operation
				if !same {
					id = uuid.New()
				}
				_, _, err := f.service.Create(t.Context(), f.users[1].ID, f.trip.ID, request.CreateSOSRequest{ClientMessageID: id, SOSType: enum.SOSTypeHealth})
				failures <- err
			})
		}
		group.Wait()
		close(failures)
		for err := range failures {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	run(true)
	var count int64
	if err := f.db.Model(&model.SOS{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("concurrent replay duplicated signals: %d %v", count, err)
	}
	run(false)
	if err := f.db.Model(&model.SOS{}).Where("closed_at IS NULL").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("concurrent replacements left open signals: %d %v", count, err)
	}
	latest, err := f.records.Latest(t.Context(), f.trip.ID, f.users[1].ID)
	if err != nil || latest.Version != 7 {
		t.Fatalf("lost version increment: %+v %v", latest, err)
	}
}

func TestSOSDispatchOfflineLiveSnapshotAndDatabaseRecovery(t *testing.T) {
	f := newSOSFixture(t)
	row := f.create(t, 1, "health", nil)
	var original outbox.Event
	if err := f.db.First(&original, "aggregate_id = ?", row.ID).Error; err != nil {
		t.Fatal(err)
	}
	f.flush(t)
	if alive, err := f.hub.HasRoom(t.Context(), f.trip.ID.String()); alive || err != nil {
		t.Fatalf("offline dispatch created room: %v %v", alive, err)
	}
	conn := f.dial(t, 0)
	var snapshot trackingModel.TripSnapshot
	readSOSEvent(t, conn, "tracking.snapshot", &snapshot)
	if snapshot.SOS[f.users[1].ID].ID != row.ID {
		t.Fatal("offline rider's SOS missing on join")
	}
	// Persist an old checkpoint to prove it cannot resurrect a resolved SOS.
	checkpoint := trackingModel.TripCheckpoint{TripID: f.trip.ID, Sequence: 1, Status: enum.TripActive, SOS: map[uuid.UUID]response.SOSResponse{row.UserID: row}}
	if err := trackingRepo.NewCheckpointRepository(f.db).Save(t.Context(), checkpoint); err != nil {
		t.Fatal(err)
	}
	resolved := parseSOS(t, f.patch(t, 1, row, `{"action":"resolve","expectedVersion":1}`, 200))
	f.flush(t)
	var changed response.SOSChanged
	for {
		readSOSEvent(t, conn, model.EventChanged, &changed)
		if changed.SOS.Version == resolved.Version {
			break
		}
	}
	if changed.SOS.Status != model.StatusResolved {
		t.Fatalf("live signal not resolved: %+v", changed)
	}
	if err := conn.WriteJSON(realtime.Envelope{Type: "tracking.resync"}); err != nil {
		t.Fatal(err)
	}
	snapshot = trackingModel.TripSnapshot{}
	readSOSEvent(t, conn, "tracking.snapshot", &snapshot)
	if len(snapshot.SOS) != 0 {
		t.Fatal("coordinator snapshot lagged behind WS event")
	}
	if _, err := f.hub.CloseRoom(t.Context(), f.trip.ID.String()); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if err := f.module.Handle(t.Context(), original); err != nil {
		t.Fatal(err)
	}
	if alive, err := f.hub.HasRoom(t.Context(), f.trip.ID.String()); alive || err != nil {
		t.Fatalf("late event recreated room: %v %v", alive, err)
	}
	fresh := f.dial(t, 0)
	snapshot = trackingModel.TripSnapshot{}
	readSOSEvent(t, fresh, "tracking.snapshot", &snapshot)
	if len(snapshot.SOS) != 0 {
		t.Fatal("stale checkpoint resurrected resolved SOS")
	}
	latest := f.create(t, 1, "accident", nil)
	// Delivering an old event reads the current signal, rather than the old row.
	if err := f.module.Handle(t.Context(), original); err != nil {
		t.Fatal(err)
	}
	readSOSEvent(t, fresh, model.EventChanged, &changed)
	if changed.SOS.ID != latest.ID || changed.SOS.Version != latest.Version {
		t.Fatalf("delayed event sent stale SOS: %+v", changed)
	}
	f.flush(t)
}
