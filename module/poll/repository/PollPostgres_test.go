package repository_test

import (
	"Road-To-Destination-BE/internal/testutil"
	authModel "Road-To-Destination-BE/module/authentication/model"
	conversationAccess "Road-To-Destination-BE/module/conversation/access"
	conversationIntegration "Road-To-Destination-BE/module/conversation/integration"
	conversationModel "Road-To-Destination-BE/module/conversation/model"
	conversationRequest "Road-To-Destination-BE/module/conversation/model/request"
	conversationRepository "Road-To-Destination-BE/module/conversation/repository"
	conversationService "Road-To-Destination-BE/module/conversation/service"
	"Road-To-Destination-BE/module/poll/integration"
	"Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/module/poll/model/request"
	"Road-To-Destination-BE/module/poll/model/response"
	"Road-To-Destination-BE/module/poll/repository"
	"Road-To-Destination-BE/module/poll/service"
	"Road-To-Destination-BE/module/poll/worker"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/share/outbox"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"strings"
	"sync"
	"testing"
	"time"
)

type pollFixture struct {
	db                                                         *gorm.DB
	records                                                    *repository.PollRepository
	polls                                                      *service.PollService
	trip, conversation, owner, creator, voter, admin, outsider uuid.UUID
}

func newPollFixture(t *testing.T) *pollFixture {
	t.Helper()
	f := &pollFixture{db: testutil.Postgres(t)}
	if err := configuration.AutoMigrate(f.db); err != nil {
		t.Fatal(err)
	}
	users := make([]authModel.User, 5)
	for i := range users {
		users[i] = authModel.User{Username: uuid.NewString(), Email: uuid.NewString() + "@example.test", Password: "test"}
		if err := f.db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	f.owner, f.creator, f.voter, f.admin, f.outsider = users[0].ID, users[1].ID, users[2].ID, users[3].ID, users[4].ID
	trip := tripModel.Trip{OwnerID: f.owner, Name: "Text polls", Visibility: true, Status: enum.TripPlanning, MemberLimit: 15, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
	if err := f.db.Create(&trip).Error; err != nil {
		t.Fatal(err)
	}
	f.trip = trip.ID
	conversation := conversationModel.NewConversation(f.trip)
	if err := f.db.Create(conversation).Error; err != nil {
		t.Fatal(err)
	}
	f.conversation = conversation.ID
	roles := []enum.TripRole{enum.TripRoleLeader, enum.TripRoleMember, enum.TripRoleMember, enum.TripRoleAdmin}
	for i, actor := range []uuid.UUID{f.owner, f.creator, f.voter, f.admin} {
		member := tripModel.TripMember{TripID: f.trip, UserID: actor, Role: roles[i], Status: enum.MembershipActive}
		if err := f.db.Create(&member).Error; err != nil {
			t.Fatal(err)
		}
	}
	f.records = repository.NewPollRepository(f.db, func(tx *gorm.DB) service.ConversationContext {
		return integration.NewConversationAdapter(conversationAccess.NewPollContext(tx))
	})
	f.polls = service.NewPollService(f.records.Transaction, f.records)
	return f
}
func pollInput() request.CreatePollRequest {
	return request.CreatePollRequest{ClientMessageID: uuid.New(), Question: "What time?", EndsAt: time.Now().UTC().Add(time.Hour), Options: []request.TextOption{{Kind: "text", Label: "07:00"}, {Kind: "text", Label: "08:00"}}}
}
func createPoll(t *testing.T, f *pollFixture) response.PollResponse {
	t.Helper()
	row, err := f.polls.CreatePoll(t.Context(), f.creator, f.conversation, pollInput())
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func TestTextPollCreateReplayChatCardAndCrossKindRetry(t *testing.T) {
	f := newPollFixture(t)
	in := pollInput()
	first, err := f.polls.CreatePoll(t.Context(), f.creator, f.conversation, in)
	if err != nil || len(first.Options) != 2 || first.Status != enum.PollStatusOpen {
		t.Fatalf("create: %v", err)
	}
	replay, err := f.polls.CreatePoll(t.Context(), f.creator, f.conversation, in)
	if err != nil || !replay.Replayed || replay.ID != first.ID {
		t.Fatalf("replay: %v", err)
	}
	in.Question = "Different question"
	if _, err := f.polls.CreatePoll(t.Context(), f.creator, f.conversation, in); !errors.Is(err, service.ErrIdempotencyConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	for table, want := range map[string]int64{"polls": 1, "poll_options": 2, "messages": 1, "outbox_events": 1} {
		var count int64
		if err := f.db.Table(table).Count(&count).Error; err != nil || count != want {
			t.Fatalf("%s: %d %v", table, count, err)
		}
	}
	chats := conversationService.NewConversationService(conversationRepository.NewConversationRepository(f.db)).WithPollCards(conversationIntegration.NewPollCardAdapter(f.records))
	history, err := chats.ListMessages(t.Context(), f.voter, f.conversation, conversationRequest.ListMessagesRequest{Limit: 20})
	if err != nil || len(history.Messages) != 1 || history.Messages[0].Poll == nil || history.Messages[0].Poll.ID != first.ID {
		t.Fatalf("chat poll card: %v", err)
	}
	if history.Messages[0].Text != nil || history.Messages[0].Kind != enum.MessageKindPoll {
		t.Fatal("poll was stored as an ordinary text message")
	}
	creatorSummary, err := chats.GetConversation(t.Context(), f.creator, f.conversation)
	if err != nil || creatorSummary.UnreadCount != 0 {
		t.Fatalf("creator's own poll increased unread count: %v", err)
	}
	voterSummary, err := chats.GetConversation(t.Context(), f.voter, f.conversation)
	if err != nil || voterSummary.UnreadCount != 1 {
		t.Fatalf("poll missing from another member's unread count: %v", err)
	}
	if _, err := f.polls.GetPoll(t.Context(), f.outsider, first.ID); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("public trip outsider: %v", err)
	}
	if _, err := f.polls.CreatePoll(t.Context(), f.outsider, f.conversation, pollInput()); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("outsider create: %v", err)
	}
	if err := configuration.AutoMigrate(f.db); err != nil {
		t.Fatalf("migration rerun: %v", err)
	}
	// The normal Message endpoint and Poll endpoint share one retry namespace.
	clientID := uuid.New()
	mutations := conversationRepository.NewMutationRepository(f.db)
	messages := conversationService.NewMessageService(func(ctx context.Context, actor, id uuid.UUID, run func(conversationService.ChatWrite) error) error {
		return mutations.Transaction(ctx, actor, id, func(tx *conversationRepository.MutationRepository) error {
			return run(conversationService.ChatWrite{Conversation: tx.Conversation, Member: tx.Member, Now: tx.Now, Messages: tx, Events: tx, State: tx})
		})
	})
	if _, _, err := messages.CreateMessage(t.Context(), f.creator, f.conversation, conversationRequest.CreateMessageRequest{ClientMessageID: clientID, Text: "ordinary text"}); err != nil {
		t.Fatal(err)
	}
	collision := pollInput()
	collision.ClientMessageID = clientID
	if _, err := f.polls.CreatePoll(t.Context(), f.creator, f.conversation, collision); !errors.Is(err, service.ErrIdempotencyConflict) {
		t.Fatalf("cross-kind retry: %v", err)
	}
}

func TestPollListsFilterAndPaginateWithinConversation(t *testing.T) {
	f := newPollFixture(t)
	first, second, third := createPoll(t, f), createPoll(t, f), createPoll(t, f)
	if _, err := f.polls.ClosePoll(t.Context(), f.creator, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.polls.CancelPoll(t.Context(), f.creator, second.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	open, err := f.polls.ListPolls(t.Context(), f.voter, f.conversation, request.ListPollsRequest{Status: "open", Limit: 20})
	if err != nil || len(open.Items) != 1 || open.Items[0].ID != third.ID {
		t.Fatalf("status filter: %v", err)
	}
	page, err := f.polls.ListPolls(t.Context(), f.voter, f.conversation, request.ListPollsRequest{Limit: 1})
	if err != nil || !page.HasMore || page.NextBeforeID == nil || len(page.Items) != 1 || page.Items[0].ID != third.ID {
		t.Fatalf("first page: %v", err)
	}
	next, err := f.polls.ListPolls(t.Context(), f.voter, f.conversation, request.ListPollsRequest{Limit: 1, BeforeID: page.NextBeforeID})
	if err != nil || len(next.Items) != 1 || next.Items[0].ID != second.ID {
		t.Fatalf("boundary page: %v", err)
	}
	if _, err := f.polls.ListPolls(t.Context(), f.outsider, f.conversation, request.ListPollsRequest{Limit: 20}); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("outsider list: %v", err)
	}
}

func TestVotesReplaceWithdrawEligibilityAndFrozenTie(t *testing.T) {
	f := newPollFixture(t)
	poll := createPoll(t, f)
	a, b := poll.Options[0].ID, poll.Options[1].ID
	first, err := f.polls.CastVote(t.Context(), f.creator, poll.ID, a)
	if err != nil || first.TotalVotes != 1 {
		t.Fatalf("first vote: %v", err)
	}
	same, err := f.polls.CastVote(t.Context(), f.creator, poll.ID, a)
	if err != nil || same.Revision != first.Revision {
		t.Fatalf("idempotent set: %v", err)
	}
	replaced, err := f.polls.CastVote(t.Context(), f.creator, poll.ID, b)
	if err != nil || replaced.TotalVotes != 1 || replaced.Options[0].VoteCount != 0 || replaced.ViewerOptionID == nil || *replaced.ViewerOptionID != b {
		t.Fatalf("replace: %v", err)
	}
	if _, err := f.polls.WithdrawVote(t.Context(), f.creator, poll.ID); err != nil {
		t.Fatal(err)
	}
	withdrawn, err := f.polls.WithdrawVote(t.Context(), f.creator, poll.ID)
	if err != nil || withdrawn.TotalVotes != 0 {
		t.Fatalf("withdraw: %v", err)
	}
	if _, err := f.polls.CastVote(t.Context(), f.creator, poll.ID, a); err != nil {
		t.Fatal(err)
	}
	if _, err := f.polls.CastVote(t.Context(), f.voter, poll.ID, b); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&tripModel.TripMember{}).Where("trip_id = ? AND user_id = ?", f.trip, f.voter).Update("status", enum.MembershipLeft).Error; err != nil {
		t.Fatal(err)
	}
	view, err := f.polls.GetPoll(t.Context(), f.creator, poll.ID)
	if err != nil || view.TotalVotes != 1 || view.EligibleVoterCount != 3 {
		t.Fatalf("departed voter remained counted: %v", err)
	}
	if _, err := f.polls.CastVote(t.Context(), f.voter, poll.ID, b); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("departed vote: %v", err)
	}
	if err := f.db.Model(&tripModel.TripMember{}).Where("trip_id = ? AND user_id = ?", f.trip, f.voter).Update("status", enum.MembershipActive).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.polls.ClosePoll(t.Context(), f.voter, poll.ID); !errors.Is(err, service.ErrForbidden) {
		t.Fatalf("ordinary member close: %v", err)
	}
	closed, err := f.polls.ClosePoll(t.Context(), f.admin, poll.ID)
	if err != nil || closed.Result == nil || !closed.Result.IsTie || len(closed.Result.WinnerOptionIDs) != 2 || closed.TotalVotes != 2 || closed.CanVote {
		t.Fatalf("tie close: %+v %v", closed.Result, err)
	}
	frozen, _ := json.Marshal(closed.Result)
	if err := f.db.Model(&tripModel.TripMember{}).Where("trip_id = ? AND user_id = ?", f.trip, f.voter).Update("status", enum.MembershipLeft).Error; err != nil {
		t.Fatal(err)
	}
	repeated, err := f.polls.ClosePoll(t.Context(), f.creator, poll.ID)
	snapshot, _ := json.Marshal(repeated.Result)
	if err != nil || string(snapshot) != string(frozen) || repeated.TotalVotes != 2 || repeated.EligibleVoterCount != 4 || repeated.Revision != closed.Revision {
		t.Fatalf("frozen counts changed: %v", err)
	}
	if err := f.db.Delete(&authModel.User{}, "id = ?", f.voter).Error; err != nil {
		t.Fatal(err)
	}
	afterDeletion, err := f.polls.GetPoll(t.Context(), f.creator, poll.ID)
	if err != nil || afterDeletion.TotalVotes != 2 || afterDeletion.Result.TotalVotes != 2 {
		t.Fatalf("physical voter deletion rewrote result: %v", err)
	}
	if _, err := f.polls.CastVote(t.Context(), f.creator, poll.ID, a); !errors.Is(err, service.ErrClosed) {
		t.Fatalf("closed vote: %v", err)
	}
	if _, err := f.polls.CancelPoll(t.Context(), f.owner, poll.ID, "cancel"); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("cancel closed: %v", err)
	}
	// Durable invalidations are replayable and contain identifiers, not questions/options.
	replay, err := conversationRepository.NewConversationRepository(f.db).ListEvents(t.Context(), f.creator, f.conversation, conversationRequest.ListEventsRequest{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range replay.Events {
		if event.Type == service.EventPollClosed {
			found = true
		}
		if strings.Contains(string(event.Payload), poll.Question) || strings.Contains(string(event.Payload), "07:00") {
			t.Fatal("poll event leaked content snapshot")
		}
	}
	if !found {
		t.Fatal("poll.closed missing from replay")
	}
}

func TestDeadlineWorkerRejectsLateVotesAndTextPollSurvivesTripActivation(t *testing.T) {
	f := newPollFixture(t)
	poll := createPoll(t, f)
	if err := f.db.Model(&tripModel.Trip{}).Where("id = ?", f.trip).Update("status", enum.TripActive).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.polls.CastVote(t.Context(), f.voter, poll.ID, poll.Options[0].ID); err != nil {
		t.Fatalf("text vote after activation: %v", err)
	}
	// Avoid wall-clock sleeps: make the persisted deadline past while keeping the
	// ends_at > created_at constraint valid.
	if err := f.db.Model(&model.Poll{}).Where("id = ?", poll.ID).Updates(map[string]any{"created_at": time.Now().Add(-2 * time.Hour), "ends_at": time.Now().Add(-time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	before, err := f.polls.GetPoll(t.Context(), f.creator, poll.ID)
	if err != nil || before.CanVote || !before.IsExpired {
		t.Fatalf("expired read: %v", err)
	}
	if _, err := f.polls.CastVote(t.Context(), f.creator, poll.ID, poll.Options[1].ID); !errors.Is(err, service.ErrClosed) {
		t.Fatalf("late vote accepted before worker: %v", err)
	}
	if _, err := f.polls.WithdrawVote(t.Context(), f.voter, poll.ID); !errors.Is(err, service.ErrClosed) {
		t.Fatalf("late withdrawal: %v", err)
	}
	deadlines := worker.NewDeadlineWorker(f.records, f.polls)
	if err := deadlines.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	closed, err := f.polls.GetPoll(t.Context(), f.creator, poll.ID)
	if err != nil || closed.Status != enum.PollStatusClosed || closed.CloseReason != "deadline" || closed.TotalVotes != 1 {
		t.Fatalf("deadline result: %+v %v", closed, err)
	}
	if err := deadlines.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	var events int64
	if err := f.db.Model(&outbox.Event{}).Where("type = ?", service.EventPollClosed).Count(&events).Error; err != nil || events != 1 {
		t.Fatalf("duplicate deadline event: %d %v", events, err)
	}
}

func TestConcurrentVotesAndCloseHaveOneConsistentResult(t *testing.T) {
	f := newPollFixture(t)
	poll := createPoll(t, f)
	start := make(chan struct{})
	results := make(chan error, 3)
	var work sync.WaitGroup
	for _, option := range []uuid.UUID{poll.Options[0].ID, poll.Options[1].ID} {
		work.Go(func() { <-start; _, err := f.polls.CastVote(t.Context(), f.voter, poll.ID, option); results <- err })
	}
	work.Go(func() { <-start; _, err := f.polls.ClosePoll(t.Context(), f.creator, poll.ID); results <- err })
	close(start)
	work.Wait()
	close(results)
	for err := range results {
		if err != nil && !errors.Is(err, service.ErrClosed) {
			t.Fatal(err)
		}
	}
	closed, err := f.polls.GetPoll(t.Context(), f.creator, poll.ID)
	if err != nil || closed.Result == nil || closed.TotalVotes > 1 || closed.TotalVotes != closed.Result.TotalVotes {
		t.Fatalf("inconsistent result: %+v %v", closed, err)
	}
	var votes int64
	if err := f.db.Model(&model.PollVote{}).Where("poll_id = ?", poll.ID).Count(&votes).Error; err != nil || votes != closed.TotalVotes {
		t.Fatalf("partial vote escaped snapshot: %d %v", votes, err)
	}
}

func TestPollVoteCompositeForeignKeyAndAtomicPublishRollback(t *testing.T) {
	f := newPollFixture(t)
	first, second := createPoll(t, f), createPoll(t, f)
	foreign := model.PollVote{PollID: first.ID, UserID: f.creator, OptionID: second.Options[0].ID}
	err := f.db.Create(&foreign).Error
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23503" {
		t.Fatalf("foreign option FK: %v", err)
	}
	if _, err := f.polls.CastVote(t.Context(), f.creator, first.ID, second.Options[0].ID); !errors.Is(err, service.ErrInvalidInput) {
		t.Fatalf("foreign option API: %v", err)
	}
	abort := errors.New("abort poll publication")
	before := map[string]int64{}
	for _, table := range []string{"messages", "polls", "poll_options", "outbox_events"} {
		var count int64
		f.db.Table(table).Count(&count)
		before[table] = count
	}
	rollback := service.NewPollService(func(ctx context.Context, actor, conversation uuid.UUID, system bool, run func(service.PollWrite) error) error {
		return f.records.Transaction(ctx, actor, conversation, system, func(tx service.PollWrite) error {
			if err := run(tx); err != nil {
				return err
			}
			return abort
		})
	}, f.records)
	if _, err := rollback.CreatePoll(t.Context(), f.creator, f.conversation, pollInput()); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	for table, want := range before {
		var count int64
		f.db.Table(table).Count(&count)
		if count != want {
			t.Fatalf("%s survived rollback: %d != %d", table, count, want)
		}
	}
	cancelled, err := f.polls.CancelPoll(t.Context(), f.creator, first.ID, "Changed plans")
	if err != nil || cancelled.Status != enum.PollStatusCancelled || cancelled.Result != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := f.polls.CancelPoll(t.Context(), f.owner, first.ID, "new reason"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.polls.ClosePoll(t.Context(), f.owner, first.ID); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("close cancelled: %v", err)
	}
	zero, err := f.polls.ClosePoll(t.Context(), f.owner, second.ID)
	if err != nil || zero.Result == nil || len(zero.Result.WinnerOptionIDs) != 0 || zero.Result.IsTie {
		t.Fatalf("zero-vote winner: %v", err)
	}
}
