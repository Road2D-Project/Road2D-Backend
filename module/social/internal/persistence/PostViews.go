package persistence

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"

	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/model/response"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PostViews batches related read data in the caller's consistent snapshot.
func PostViews(ctx context.Context, db *gorm.DB, reader PostContextReader, actor uuid.UUID, posts []postModel.Post) ([]response.PostResponse, error) {
	result := make([]response.PostResponse, 0, len(posts))
	if len(posts) == 0 {
		return result, nil
	}
	var ids, authors, trips, locations []uuid.UUID
	for _, post := range posts {
		ids = append(ids, post.ID)
		if post.AuthorID != nil {
			authors = append(authors, *post.AuthorID)
		}
		if post.TripID != nil {
			trips = append(trips, *post.TripID)
		}
		if post.LocationID != nil {
			locations = append(locations, *post.LocationID)
		}
	}
	profiles, err := Profiles(db, authors)
	if err != nil {
		return nil, err
	}
	assets := map[uuid.UUID][]response.PostAssetResponse{}
	if media, ok := reader.(PostAssetReader); ok {
		assets, err = media.ListPostAssets(ctx, ids)
		if err != nil {
			return nil, err
		}
	}
	tripRows, err := reader.GetVisibleTripSummaries(ctx, actor, trips)
	if err != nil {
		return nil, err
	}
	tripCards := map[uuid.UUID]TripSummary{}
	for _, row := range tripRows {
		tripCards[row.ID] = row
	}
	locationRows, err := reader.GetVerifiedCatalogLocations(ctx, locations)
	if err != nil {
		return nil, err
	}
	locationCards := map[uuid.UUID]common2.CatalogLocation{}
	for _, row := range locationRows {
		locationCards[row.ID] = common2.CatalogLocation{ID: row.ID, Name: row.Name, Lat: row.Lat, Lng: row.Lng}
	}
	type counts struct {
		PostID uuid.UUID
		Count  int64
		Own    bool
	}
	var likes, comments []counts
	if err := db.Table("post_reactions").Select("post_id, count(*) AS count, bool_or(user_id = ?) AS own", actor).Where("post_id IN ?", ids).Group("post_id").Scan(&likes).Error; err != nil {
		return nil, err
	}
	if err := db.Table("post_comments").Select("post_id, count(*) AS count").Where("post_id IN ? AND deleted_at IS NULL", ids).Group("post_id").Scan(&comments).Error; err != nil {
		return nil, err
	}
	likeMap, commentMap := map[uuid.UUID]counts{}, map[uuid.UUID]int64{}
	for _, row := range likes {
		likeMap[row.PostID] = row
	}
	for _, row := range comments {
		commentMap[row.PostID] = row.Count
	}
	var saved []uuid.UUID
	if err := db.Table("post_bookmarks").Where("user_id = ? AND post_id IN ?", actor, ids).Pluck("post_id", &saved).Error; err != nil {
		return nil, err
	}
	bookmarks := map[uuid.UUID]bool{}
	for _, id := range saved {
		bookmarks[id] = true
	}

	type ratingStats struct {
		PostID  uuid.UUID
		Count   int64
		Average *float64
		Own     *int
	}
	var ratingRows []ratingStats
	if err := db.Table("post_ratings").Select("post_id, COUNT(*) AS count, AVG(score) AS average, MAX(CASE WHEN user_id=? THEN score END) AS own", actor).Where("post_id IN ?", ids).Group("post_id").Scan(&ratingRows).Error; err != nil {
		return nil, err
	}
	ratings := map[uuid.UUID]ratingStats{}
	for _, row := range ratingRows {
		ratings[row.PostID] = row
	}
	for _, post := range posts {
		view := response.PostResponse{Type: post.Type, RecruitmentType: post.RecruitmentType, TripDisplayFields: post.TripDisplayFields, ArchivedAt: post.ArchivedAt,
			RatingAverage: ratings[post.ID].Average, RatingCount: ratings[post.ID].Count, ViewerRating: ratings[post.ID].Own, ID: post.ID, Body: post.Body, Audience: post.Audience, Revision: post.Revision, CreatedTime: post.CreatedAt, EditedAt: post.EditedAt,
			LikeCount: likeMap[post.ID].Count, CommentCount: commentMap[post.ID], ViewerHasLiked: likeMap[post.ID].Own, ViewerHasBookmarked: bookmarks[post.ID], CursorKey: common2.Boundary{CreatedAt: post.CreatedAt, ID: post.ID}}
		if view.TripDisplayFields == nil {
			view.TripDisplayFields = []enum.TripDisplayField{}
		}
		view.Archived = post.ArchivedAt != nil
		if view.Archived {
			view.ArchiveReason = "manual"
		}
		if post.Type == enum.PostTypeRecruitment {
			card, available := TripSummary{}, false
			if post.TripID != nil {
				card, available = tripCards[*post.TripID]
			}
			reason := ""
			switch {
			case !available:
				reason = "trip_unavailable"
			case !card.Visibility:
				reason = "trip_private"
			case card.Status != enum.TripPlanning:
				reason = "trip_closed"
			case card.ActiveMemberCount >= card.MemberLimit:
				reason = "trip_full"
			}
			if reason != "" {
				view.Archived = true
				view.ArchiveReason = reason
			}
		}
		view.Assets = assets[post.ID]
		if view.Assets == nil {
			view.Assets = []response.PostAssetResponse{}
		}
		if post.AuthorID != nil {
			if author, ok := profiles[*post.AuthorID]; ok {
				view.Author = &author
			}
			view.CanEdit = *post.AuthorID == actor
			view.CanDelete = view.CanEdit
		}
		if post.HasTripAttachment {
			view.TripAttachment = &common2.TripAttachment{Type: "trip"}
			if post.TripID != nil {
				if card, ok := tripCards[*post.TripID]; ok {
					attachment := &common2.TripAttachment{Type: "trip", Available: true, ID: &card.ID, Name: card.Name}
					if post.Type == enum.PostTypeTrip {
						for _, field := range post.TripDisplayFields {
							switch field {
							case enum.TripDisplayStatus:
								attachment.Status = &card.Status
							case enum.TripDisplayTotalDistance:
								attachment.TotalDistance = &card.TotalDistance
							case enum.TripDisplayStartTime:
								attachment.StartTime = card.StartTime
							case enum.TripDisplayEndTime:
								attachment.EndTime = card.EndTime
							case enum.TripDisplayRouteEndpoints:
								attachment.Origin = card.Origin
								attachment.Destination = card.Destination
							case enum.TripDisplayNote:
								attachment.Note = &card.Note
							}
						}
						view.CanRate = post.ArchivedAt == nil && card.Status == enum.TripCompleted && card.ViewerIsParticipant
					} else {
						attachment.Status = &card.Status
						attachment.TotalDistance = &card.TotalDistance
						attachment.StartTime = card.StartTime
						attachment.Origin = card.Origin
						attachment.Destination = card.Destination
					}
					view.TripAttachment = attachment
				}
			}
		}
		if post.LocationID != nil {
			if card, ok := locationCards[*post.LocationID]; ok {
				view.Location = &card
			}
		}
		result = append(result, view)
	}
	return result, nil
}

func ReadPost(ctx context.Context, db *gorm.DB, contexts PostContextReader, actor, id uuid.UUID) (response.PostResponse, error) {
	var post postModel.Post
	err := VisiblePosts(db.Model(&postModel.Post{}), actor).Where("posts.id = ?", id).First(&post).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return response.PostResponse{}, common2.ErrNotFound
	}
	if err != nil {
		return response.PostResponse{}, err
	}
	views, err := PostViews(ctx, db, contexts, actor, []postModel.Post{post})
	if err != nil {
		return response.PostResponse{}, err
	}
	return views[0], nil
}
