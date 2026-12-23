package repository

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	notifications "Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/trip/model"
	"context"
	"github.com/google/uuid"
)

// NotifyMembership participates in the locked membership transaction; a failure
// rolls back the admission decision as well as the notification and outbox.
func (r *TripMemberRepository) NotifyMembership(ctx context.Context, actor uuid.UUID, member *model.TripMember, kind string) error {
	if r == nil || r.db == nil || !r.rosterLocked || member == nil {
		return ErrInternalServerError
	}
	var trip model.Trip
	if err := r.db.WithContext(ctx).Select("id", "name").First(&trip, "id = ?", member.TripID).Error; err != nil {
		return err
	}
	recipients := []uuid.UUID{}
	switch kind {
	case notificationModel.TripJoinRequested, notificationModel.TripInvitationSuggested:
		staff, err := r.ListActiveMembers(ctx, member.TripID)
		if err != nil {
			return err
		}
		for _, person := range staff {
			if person.Role.CanManageMembers() {
				recipients = append(recipients, person.UserID)
			}
		}
	case notificationModel.TripJoinAccepted, notificationModel.TripJoinRejected, notificationModel.TripInvitationCreated:
		recipients = append(recipients, member.UserID)
	case notificationModel.TripInvitationAccepted, notificationModel.TripInvitationDeclined, notificationModel.TripSuggestionRejected:
		if member.InvitorID != nil {
			recipients = append(recipients, *member.InvitorID)
		}
	default:
		return ErrInternalServerError
	}
	for _, recipient := range recipients {
		if err := notifications.Append(r.db.WithContext(ctx), recipient, actor, kind, notificationModel.Data{TripID: &trip.ID, TripName: trip.Name, UserID: &member.UserID}); err != nil {
			return err
		}
	}
	return nil
}
