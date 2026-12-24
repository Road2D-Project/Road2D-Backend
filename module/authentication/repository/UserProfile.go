package repository

import (
	"context"
	"database/sql"

	"Road-To-Destination-BE/module/authentication/model"
	"github.com/google/uuid"
)

func (u *UserRepository) FindUserProfile(ctx context.Context, viewer, target uuid.UUID) (*UserProfileRow, error) {
	var row UserProfileRow
	result := u.db.WithContext(ctx).Raw(`SELECT u.id,u.created_at,u.updated_at,u.username,
		u.display_name,u.bio,u.vehicle_name,u.avatar_url,u.cover_url,
		CASE WHEN u.id=@viewer THEN u.email ELSE '' END AS email,
		CASE WHEN u.id=@viewer THEN u.number_phone ELSE '' END AS number_phone,
		CASE WHEN u.id=@viewer THEN u.vehicle_note ELSE '' END AS vehicle_note,
		(SELECT count(*) FROM user_follows f WHERE f.following_id=u.id) AS follower_count,
		(SELECT count(*) FROM user_follows f WHERE f.follower_id=u.id) AS following_count,
		EXISTS(SELECT 1 FROM user_follows f WHERE f.follower_id=@viewer AND f.following_id=u.id) AS viewer_is_following,
		COALESCE((SELECT CASE WHEN f.status='accepted' THEN 'friends' WHEN f.status='pending' AND f.requester_id=@viewer THEN 'outgoing' WHEN f.status='pending' THEN 'incoming' ELSE 'none' END FROM friendships f WHERE ((f.user_low_id=@viewer AND f.user_high_id=u.id) OR (f.user_high_id=@viewer AND f.user_low_id=u.id)) LIMIT 1),'none') AS friend_relation,
		(SELECT count(*) FROM trip_members m JOIN trips t ON t.id=m.trip_id WHERE m.user_id=u.id AND m.status='active' AND t.status='completed' AND (u.id=@viewer OR t.visibility)) AS completed_trip_count
		FROM users u WHERE u.id=@target`, sql.Named("viewer", viewer), sql.Named("target", target)).Scan(&row)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrUserNotFound
	}
	return &row, nil
}

func (u *UserRepository) UpdateUserProfile(ctx context.Context, actor uuid.UUID, changes model.UserProfileChanges) error {
	values := map[string]any{}
	for column, value := range map[string]*string{
		"display_name": changes.DisplayName,
		"bio":          changes.Bio,
		"vehicle_name": changes.VehicleName,
		"vehicle_note": changes.VehicleNote,
	} {
		if value != nil {
			values[column] = *value
		}
	}
	if len(values) == 0 {
		return nil
	}
	result := u.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", actor).Updates(values)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrUserNotFound
	}
	return nil
}
