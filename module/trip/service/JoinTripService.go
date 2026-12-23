package service

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	notificationModel "Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/share"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"

	"github.com/google/uuid"
)

type JoinTripFinder interface {
	FindTripByID(context.Context, uuid.UUID) (*model.Trip, error)
	FindTripByInviteToken(context.Context, string) (*model.Trip, error)
}

type JoinTripService struct {
	trips       JoinTripFinder
	transaction TripMembershipTransaction
}

func NewJoinTripService(trips JoinTripFinder, transaction TripMembershipTransaction) *JoinTripService {
	return &JoinTripService{trips: trips, transaction: transaction}
}

// Join accepts an invite token for either a public or a private trip. It only
// creates a request; a leader/admin still has to approve the applicant.
func (s *JoinTripService) Join(ctx context.Context, user *authModel.AuthUser, token string, message string) (*response.TripMemberResponse, error) {
	if user == nil {
		return nil, errors.New("missing current user")
	}
	trip, err := s.trips.FindTripByInviteToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.join(ctx, user, trip.ID, false, token, message)
}

// JoinPublic supports discovery without exposing or requiring an invite token.
func (s *JoinTripService) JoinPublic(ctx context.Context, user *authModel.AuthUser, tripID uuid.UUID, message string) (*response.TripMemberResponse, error) {
	if user == nil {
		return nil, errors.New("missing current user")
	}
	trip, err := s.trips.FindTripByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if !trip.Visibility {
		return nil, repository.ErrTripNotFound
	}
	return s.join(ctx, user, tripID, true, "", message)
}

func (s *JoinTripService) join(ctx context.Context, user *authModel.AuthUser, tripID uuid.UUID, publicOnly bool, token string, message string) (*response.TripMemberResponse, error) {
	message, err := share.CleanJoinMessage(message)
	if err != nil {
		return nil, err
	}
	var result *model.TripMember
	err = s.transaction(ctx, tripID, func(trip *model.Trip, members TripMembershipStore) error {
		// Recheck under the trip lock: visibility or token may have changed
		// between the initial lookup and this transaction.
		if publicOnly && !trip.Visibility {
			return repository.ErrTripNotFound
		}
		if !publicOnly && trip.InviteToken != token {
			return repository.ErrInviteNotFound
		}
		if err := requireMutableTripRoster(trip); err != nil {
			return err
		}
		member, err := members.FindMemberById(ctx, user.ID, tripID)
		if err != nil && !errors.Is(err, repository.ErrUserNotTripMember) {
			return err
		}
		if member != nil {
			switch {
			case member.Status.IsActive():
				return repository.ErrAlreadyTripMember
			case member.Status.IsInvited():
				return repository.ErrAlreadyInvited
			case member.Status.IsPending():
				return repository.ErrJoinRequestPending
			case !member.Status.CanRejoin():
				return repository.ErrAlreadyTripMember
			}
		}
		active, err := members.CountActiveMembers(ctx, tripID)
		if err != nil {
			return err
		}
		if err := seatsFit(active+1, trip.MemberLimit); err != nil {
			return err
		}
		if member == nil {
			result, err = members.AddMember(ctx, user.ID, tripID, enum.TripRoleMember, enum.MembershipPending, user.Username, nil)
			if err != nil {
				return err
			}
			result.JoinMessage = message
			if err := members.UpdateMember(ctx, result); err != nil {
				return err
			}
			return members.NotifyMembership(ctx, user.ID, result, notificationModel.TripJoinRequested)
		}
		member.JoinMessage = message
		member.InvitorName = nil
		member.InvitorID = nil
		member.Role = enum.TripRoleMember
		member.Status = enum.MembershipPending
		member.JoinedAt = nil
		if err := members.UpdateMember(ctx, member); err != nil {
			return err
		}
		result = member
		return members.NotifyMembership(ctx, user.ID, result, notificationModel.TripJoinRequested)
	})
	if err != nil {
		return nil, err
	}
	return response.FromTripMemberPtr(result), nil
}
