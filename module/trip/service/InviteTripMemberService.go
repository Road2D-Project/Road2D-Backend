package service

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"

	"github.com/google/uuid"
)

type InviteTripMemberService struct{ transaction TripMembershipTransaction }

func NewInviteTripMemberService(transaction TripMembershipTransaction) *InviteTripMemberService {
	return &InviteTripMemberService{transaction: transaction}
}

// Invite checks the inviter's current role under the trip lock. A member's
// suggestion requires staff approval, then the invitee's own acceptance.
func (s *InviteTripMemberService) Invite(ctx context.Context, invitedUserID, tripID, invitorID uuid.UUID, invitorName string) (*response.TripMemberResponse, error) {
	if invitedUserID == invitorID {
		return nil, repository.ErrCannotInviteSelf
	}
	var result *model.TripMember
	err := s.transaction(ctx, tripID, func(trip *model.Trip, members TripMembershipStore) error {
		if err := requireMutableTripRoster(trip); err != nil {
			return err
		}
		role, err := members.FindTripActiveMemberRole(ctx, tripID, invitorID)
		if err != nil {
			return err
		}
		member, err := members.FindMemberById(ctx, invitedUserID, tripID)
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
		status := enum.MembershipPending
		if role.CanManageMembers() {
			status = enum.MembershipInvited
		}
		if member == nil {
			result, err = members.AddMember(ctx, invitedUserID, tripID, enum.TripRoleMember, status, "", &invitorName)
			if err != nil {
				return err
			}
			member = result
		}
		member.JoinMessage = ""
		member.InvitorName = &invitorName
		member.InvitorID = &invitorID
		member.Role = enum.TripRoleMember
		member.Status = status
		member.JoinedAt = nil
		if err := members.UpdateMember(ctx, member); err != nil {
			return err
		}
		result = member
		kind := notificationModel.TripInvitationSuggested
		if status.IsInvited() {
			kind = notificationModel.TripInvitationCreated
		}
		return members.NotifyMembership(ctx, invitorID, result, kind)
	})
	if err != nil {
		return nil, err
	}
	return response.FromTripMemberPtr(result), nil
}
