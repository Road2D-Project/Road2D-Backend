package service

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

type TripJoinRequestReader interface {
	ListPendingMembers(context.Context, uuid.UUID) ([]model.TripMember, error)
}

type TripJoinRequestRoleCache interface {
	SetCachedTripMemberRole(context.Context, uuid.UUID, uuid.UUID, enum.TripRole) error
}

type TripJoinRequestService struct {
	transaction TripMembershipTransaction
	reads       TripJoinRequestReader
	roleCache   TripJoinRequestRoleCache
}

func NewTripJoinRequestService(transaction TripMembershipTransaction, reads TripJoinRequestReader, roleCache TripJoinRequestRoleCache) *TripJoinRequestService {
	return &TripJoinRequestService{transaction: transaction, reads: reads, roleCache: roleCache}
}

func (s *TripJoinRequestService) List(ctx context.Context, id uuid.UUID) (*response.TripJoinRequestListResponse, error) {
	rows, err := s.reads.ListPendingMembers(ctx, id)
	if err != nil {
		return nil, err
	}
	items := make([]response.TripJoinRequestResponse, 0, len(rows))
	for i := range rows {
		items = append(items, response.TripJoinRequestResponse{TripMemberResponse: response.FromTripMember(&rows[i]), Message: rows[i].JoinMessage})
	}
	return &response.TripJoinRequestListResponse{JoinRequests: items}, nil
}

func (s *TripJoinRequestService) Accept(ctx context.Context, actorID, userID, tripID uuid.UUID) (*response.TripMemberResponse, error) {
	return s.respond(ctx, actorID, userID, tripID, enum.MembershipActive)
}

func (s *TripJoinRequestService) Reject(ctx context.Context, actorID, userID, tripID uuid.UUID) (*response.TripMemberResponse, error) {
	return s.respond(ctx, actorID, userID, tripID, enum.MembershipRejected)
}

func (s *TripJoinRequestService) respond(ctx context.Context, actorID, userID, tripID uuid.UUID, status enum.MembershipStatus) (*response.TripMemberResponse, error) {
	var result *model.TripMember
	err := s.transaction(ctx, tripID, func(trip *model.Trip, members TripMembershipStore) error {
		if err := requireMutableTripRoster(trip); err != nil {
			return err
		}
		role, err := members.FindTripActiveMemberRole(ctx, tripID, actorID)
		if err != nil {
			return err
		}
		if !role.CanManageMembers() {
			return repository.ErrInsufficientMemberRole
		}
		member, err := members.FindMemberById(ctx, userID, tripID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotTripMember) {
				return repository.ErrJoinRequestNotFound
			}
			return err
		}
		if !member.Status.IsPending() {
			return repository.ErrJoinRequestNotPending
		}
		// Pending suggestions have an inviter; approving one sends an invitation.
		// A self-request has no inviter and already carries the user's consent.
		if status.IsActive() && member.InvitorName != nil {
			status = enum.MembershipInvited
		}
		if status != enum.MembershipRejected {
			active, err := members.CountActiveMembers(ctx, tripID)
			if err != nil {
				return err
			}
			if err := seatsFit(active+1, trip.MemberLimit); err != nil {
				return err
			}
		}
		member.JoinedAt = nil
		if status.IsActive() {
			now := time.Now().UTC()
			member.JoinedAt = &now
		}
		member.Role = enum.TripRoleMember
		member.Status = status
		if err := members.UpdateMember(ctx, member); err != nil {
			return err
		}
		result = member
		kind := notificationModel.TripJoinRejected
		switch {
		case status.IsInvited():
			kind = notificationModel.TripInvitationCreated
		case status.IsActive():
			kind = notificationModel.TripJoinAccepted
		case member.InvitorName != nil:
			kind = notificationModel.TripSuggestionRejected
		}
		return members.NotifyMembership(ctx, actorID, result, kind)
	})
	if err != nil {
		return nil, err
	}
	if result.Status.IsActive() && s.roleCache != nil {
		_ = s.roleCache.SetCachedTripMemberRole(ctx, tripID, userID, result.Role)
	}
	return response.FromTripMemberPtr(result), nil
}
