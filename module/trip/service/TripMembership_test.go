package service

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type stubMembership struct {
	notifications []string
	notifyErr     error
	trip          *model.Trip
	member        *model.TripMember
	pending       []model.TripMember
	added         *model.TripMember
	updated       *model.TripMember
	kicked        *model.TripMember
	active        int
	findErr       error
	actorRole     enum.TripRole
	roleErr       error
}

func (s *stubMembership) NotifyMembership(_ context.Context, _ uuid.UUID, _ *model.TripMember, kind string) error {
	s.notifications = append(s.notifications, kind)
	return s.notifyErr
}

func (s *stubMembership) AssignBranch(context.Context, *model.TripMember, uuid.UUID) error {
	return nil
}

func (s *stubMembership) FindTripByID(context.Context, uuid.UUID) (*model.Trip, error) {
	if s.trip == nil {
		return nil, repository.ErrTripNotFound
	}
	copied := *s.trip
	return &copied, nil
}

func (s *stubMembership) FindMemberById(context.Context, uuid.UUID, uuid.UUID) (*model.TripMember, error) {
	if s.findErr != nil {
		return nil, s.findErr
	}
	if s.member == nil {
		return nil, repository.ErrUserNotTripMember
	}
	copied := *s.member
	return &copied, nil
}

func (s *stubMembership) UpdateMember(_ context.Context, member *model.TripMember) error {
	copied := *member
	s.updated = &copied
	return nil
}

func (s *stubMembership) AddMember(_ context.Context, userId, tripId uuid.UUID, role enum.TripRole, status enum.MembershipStatus, nickname string, invitorName *string) (*model.TripMember, error) {
	s.added = &model.TripMember{
		UserID: userId, TripID: tripId, Role: role, Status: status, Nickname: nickname, InvitorName: invitorName,
	}
	return s.added, nil
}

func (s *stubMembership) CountActiveMembers(context.Context, uuid.UUID) (int, error) {
	return s.active, nil
}

func (s *stubMembership) ListPendingMembers(context.Context, uuid.UUID) ([]model.TripMember, error) {
	return s.pending, nil
}

func (s *stubMembership) ListInvitedMembers(context.Context, uuid.UUID) ([]model.TripMember, error) {
	return nil, nil
}

func (s *stubMembership) ListActiveMembers(context.Context, uuid.UUID) ([]model.TripMember, error) {
	if s.member == nil {
		return nil, nil
	}
	return []model.TripMember{*s.member}, nil
}

func (s *stubMembership) ApplyKick(_ context.Context, member *model.TripMember) error {
	copied := *member
	s.kicked = &copied
	return nil
}

type stubRoleCache struct {
	setRole enum.TripRole
	deleted bool
}

func (s *stubRoleCache) SetCachedTripMemberRole(_ context.Context, _, _ uuid.UUID, role enum.TripRole) error {
	s.setRole = role
	return nil
}

func (s *stubRoleCache) DeleteCachedTripMemberRole(context.Context, uuid.UUID, uuid.UUID) error {
	s.deleted = true
	return nil
}

func TestMemberInviteStaysPendingUntilApproval(t *testing.T) {
	store := &stubMembership{trip: &model.Trip{MemberLimit: 15}, actorRole: enum.TripRoleMember}
	invitor, invited := uuid.New(), uuid.New()
	got, err := NewInviteTripMemberService(store.transaction).Invite(context.Background(), invited, uuid.New(), invitor, "ann")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != enum.MembershipPending || store.added.InvitorName == nil || *store.added.InvitorName != "ann" {
		t.Fatalf("got %+v added %+v", got, store.added)
	}
	if store.updated.InvitorID == nil || *store.updated.InvitorID != invitor || len(store.notifications) != 1 || store.notifications[0] != notificationModel.TripInvitationSuggested {
		t.Fatal("suggestion lost actor ID or notified as a direct invitation")
	}
}

func TestLeaderInviteWaitsForTheInvitee(t *testing.T) {
	store := &stubMembership{trip: &model.Trip{MemberLimit: 15}}
	got, err := NewInviteTripMemberService(store.transaction).Invite(context.Background(), uuid.New(), uuid.New(), uuid.New(), "lead")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != enum.MembershipInvited {
		t.Fatalf("status = %s", got.Status)
	}
	if len(store.notifications) != 1 || store.notifications[0] != notificationModel.TripInvitationCreated {
		t.Fatal("direct invitation did not notify invitee")
	}
}

func TestAdmissionNotificationFailureAbortsResultAndRoleCache(t *testing.T) {
	injected := errors.New("notification persistence unavailable")
	store := &stubMembership{trip: &model.Trip{MemberLimit: 15}, member: &model.TripMember{UserID: uuid.New(), TripID: uuid.New(), Status: enum.MembershipPending}, notifyErr: injected}
	cache := &stubRoleCache{}
	result, err := NewTripJoinRequestService(store.transaction, store, cache).Accept(t.Context(), uuid.New(), store.member.UserID, store.member.TripID)
	if !errors.Is(err, injected) || result != nil || cache.setRole != 0 {
		t.Fatalf("notification failure result=%v err=%v cache=%v", result, err, cache.setRole)
	}
}

func TestAcceptJoinRequestSeatsTheUser(t *testing.T) {
	userID, tripID := uuid.New(), uuid.New()
	store := &stubMembership{
		trip:   &model.Trip{MemberLimit: 15},
		member: &model.TripMember{UserID: userID, TripID: tripID, Role: enum.TripRoleMember, Status: enum.MembershipPending},
		active: 2,
	}
	cache := &stubRoleCache{}
	got, err := NewTripJoinRequestService(store.transaction, store, cache).Accept(context.Background(), uuid.New(), userID, tripID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != enum.MembershipActive || cache.setRole != enum.TripRoleMember {
		t.Fatalf("got %+v cache %s", got, cache.setRole)
	}
}

func TestAcceptJoinRequestStopsAtTheCap(t *testing.T) {
	store := &stubMembership{
		trip:   &model.Trip{MemberLimit: 15},
		member: &model.TripMember{Status: enum.MembershipPending, Role: enum.TripRoleMember},
		active: 15,
	}
	_, err := NewTripJoinRequestService(store.transaction, store, nil).Accept(context.Background(), uuid.New(), uuid.New(), uuid.New())
	if !errors.Is(err, repository.ErrTripMemberLimit) {
		t.Fatalf("got %v", err)
	}
}

func TestKickRefusesTheLeader(t *testing.T) {
	store := &stubMembership{trip: &model.Trip{}, member: &model.TripMember{Status: enum.MembershipActive, Role: enum.TripRoleLeader}}
	err := NewKickTripMemberService(store, store, &stubRoleCache{}).Kick(context.Background(), uuid.New(), uuid.New(), uuid.New(), enum.TripRoleLeader)
	if !errors.Is(err, repository.ErrCannotKickLeader) {
		t.Fatalf("got %v", err)
	}
}

func TestKickAdminCannotRemoveAnotherAdmin(t *testing.T) {
	store := &stubMembership{trip: &model.Trip{}, member: &model.TripMember{Status: enum.MembershipActive, Role: enum.TripRoleAdmin}}
	err := NewKickTripMemberService(store, store, nil).Kick(context.Background(), uuid.New(), uuid.New(), uuid.New(), enum.TripRoleAdmin)
	if !errors.Is(err, repository.ErrInsufficientKickRole) {
		t.Fatalf("got %v", err)
	}
}

func TestUpdateNicknameIsOnlyForYourself(t *testing.T) {
	nickname := "scout"
	store := &stubMembership{trip: &model.Trip{}, member: &model.TripMember{Status: enum.MembershipActive, Role: enum.TripRoleMember}}
	_, err := NewTripMemberService(store, store, nil).Update(context.Background(), uuid.New(), uuid.New(), uuid.New(), enum.TripRoleLeader, request.UpdateTripMemberRequest{
		Nickname: &nickname,
	})
	if !errors.Is(err, repository.ErrCannotUpdateOtherNickname) {
		t.Fatalf("got %v", err)
	}
}

func TestLeaderCanAppointAdmin(t *testing.T) {
	actor, target, tripID := uuid.New(), uuid.New(), uuid.New()
	role := enum.TripRoleAdmin
	store := &stubMembership{trip: &model.Trip{}, member: &model.TripMember{UserID: target, Status: enum.MembershipActive, Role: enum.TripRoleMember}}
	cache := &stubRoleCache{}
	got, err := NewTripMemberService(store, store, cache).Update(context.Background(), actor, target, tripID, enum.TripRoleLeader, request.UpdateTripMemberRequest{
		Role: &role,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Role != enum.TripRoleAdmin || cache.setRole != enum.TripRoleAdmin {
		t.Fatalf("got %+v cache %s", got, cache.setRole)
	}
}

func TestActiveTripBlocksMemberMutations(t *testing.T) {
	tripID, actorID, targetID := uuid.New(), uuid.New(), uuid.New()
	activeTrip := &model.Trip{Status: enum.TripActive, MemberLimit: 15}
	activeTrip.ID = tripID
	newStore := func(status enum.MembershipStatus) *stubMembership {
		return &stubMembership{
			trip: activeTrip,
			member: &model.TripMember{
				TripID: tripID, UserID: targetID, Status: status, Role: enum.TripRoleMember,
			},
		}
	}

	t.Run("invite", func(t *testing.T) {
		store := newStore(enum.MembershipLeft)
		_, err := NewInviteTripMemberService(store.transaction).Invite(context.Background(), targetID, tripID, actorID, "leader")
		assertTripRosterLocked(t, err)
		if store.added != nil || store.updated != nil {
			t.Fatal("active trip invite mutated the roster")
		}
	})

	t.Run("join request response", func(t *testing.T) {
		store := newStore(enum.MembershipPending)
		_, err := NewTripJoinRequestService(store.transaction, store, nil).Accept(context.Background(), actorID, targetID, tripID)
		assertTripRosterLocked(t, err)
		if store.updated != nil {
			t.Fatal("active trip join request mutated the roster")
		}
	})

	t.Run("invitation response", func(t *testing.T) {
		store := newStore(enum.MembershipInvited)
		_, err := NewTripInvitationService(store.transaction, store, nil).Accept(context.Background(), targetID, tripID)
		assertTripRosterLocked(t, err)
		if store.updated != nil {
			t.Fatal("active trip invitation mutated the roster")
		}
	})

	t.Run("kick", func(t *testing.T) {
		store := newStore(enum.MembershipActive)
		err := NewKickTripMemberService(store, store, nil).Kick(context.Background(), actorID, targetID, tripID, enum.TripRoleLeader)
		assertTripRosterLocked(t, err)
		if store.kicked != nil {
			t.Fatal("active trip kick mutated the roster")
		}
	})

	t.Run("member update", func(t *testing.T) {
		store := newStore(enum.MembershipActive)
		nickname := "new-name"
		_, err := NewTripMemberService(store, store, nil).Update(context.Background(), targetID, targetID, tripID, enum.TripRoleMember, request.UpdateTripMemberRequest{Nickname: &nickname})
		assertTripRosterLocked(t, err)
		if store.updated != nil {
			t.Fatal("active trip member update mutated the roster")
		}
	})

	t.Run("branch assignment", func(t *testing.T) {
		store := newStore(enum.MembershipActive)
		err := NewTripMemberService(store, store, nil).AssignBranch(context.Background(), tripID, targetID, uuid.New())
		assertTripRosterLocked(t, err)
	})
}

func assertTripRosterLocked(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, repository.ErrTripRosterLocked) {
		t.Fatalf("got %v, want %v", err, repository.ErrTripRosterLocked)
	}
}

func (s *stubMembership) transaction(_ context.Context, _ uuid.UUID, run func(*model.Trip, TripMembershipStore) error) error {
	if s.trip == nil {
		return repository.ErrTripNotFound
	}
	trip := *s.trip
	return run(&trip, s)
}

func (s *stubMembership) FindTripActiveMemberRole(context.Context, uuid.UUID, uuid.UUID) (enum.TripRole, error) {
	return s.actorRole, s.roleErr
}
