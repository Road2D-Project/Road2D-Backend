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

type TripInvitationReader interface {
	ListInvitedMembers(context.Context, uuid.UUID) ([]model.TripMember, error)
}

type TripInvitationRoleCache interface {
	SetCachedTripMemberRole(context.Context, uuid.UUID, uuid.UUID, enum.TripRole) error
}

type TripInvitationService struct {
	transaction TripMembershipTransaction
	reads       TripInvitationReader
	roleCache   TripInvitationRoleCache
}

func NewTripInvitationService(transaction TripMembershipTransaction, reads TripInvitationReader, roleCache TripInvitationRoleCache) *TripInvitationService {
	return &TripInvitationService{transaction: transaction, reads: reads, roleCache: roleCache}
}

func (s *TripInvitationService) List(ctx context.Context, id uuid.UUID) (*response.TripInvitationListResponse, error) {
	rows, err := s.reads.ListInvitedMembers(ctx, id)
	if err != nil {
		return nil, err
	}
	items := make([]response.TripMemberResponse, 0, len(rows))
	for i := range rows {
		items = append(items, response.FromTripMember(&rows[i]))
	}
	return &response.TripInvitationListResponse{Invitations: items}, nil
}

func (s *TripInvitationService) Accept(ctx context.Context, userID, tripID uuid.UUID) (*response.TripMemberResponse, error) {
	return s.respond(ctx, userID, tripID, enum.MembershipActive)
}

func (s *TripInvitationService) Reject(ctx context.Context, userID, tripID uuid.UUID) (*response.TripMemberResponse, error) {
	return s.respond(ctx, userID, tripID, enum.MembershipRejected)
}

func (s *TripInvitationService) respond(ctx context.Context, userID, tripID uuid.UUID, status enum.MembershipStatus) (*response.TripMemberResponse, error) {
	var result *model.TripMember
	err := s.transaction(ctx, tripID, func(trip *model.Trip, members TripMembershipStore) error {
		if err := requireMutableTripRoster(trip); err != nil {
			return err
		}
		member, err := members.FindMemberById(ctx, userID, tripID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotTripMember) {
				return repository.ErrInvitationNotFound
			}
			return err
		}
		if !member.Status.IsInvited() {
			return repository.ErrInvitationNotPending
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
		kind := notificationModel.TripInvitationDeclined
		if status.IsActive() {
			kind = notificationModel.TripInvitationAccepted
		}
		return members.NotifyMembership(ctx, userID, result, kind)
	})
	if err != nil {
		return nil, err
	}
	if result.Status.IsActive() && s.roleCache != nil {
		_ = s.roleCache.SetCachedTripMemberRole(ctx, tripID, userID, result.Role)
	}
	return response.FromTripMemberPtr(result), nil
}
