package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"

	"Road-To-Destination-BE/module/friend/model/response"
	"Road-To-Destination-BE/module/friend/repository"
	"Road-To-Destination-BE/module/share/search"
	"github.com/google/uuid"
)

var ErrInvalidSearchPage = errors.New("invalid search pagination")

type friendSearchPageStore interface {
	SearchPage(context.Context, uuid.UUID, string, string, *repository.FriendSearchBoundary, int) ([]repository.FriendSearchCandidate, error)
}

type friendSearchCursor struct {
	Viewer   uuid.UUID                       `json:"viewer"`
	Scope    string                          `json:"scope"`
	Boundary repository.FriendSearchBoundary `json:"boundary"`
}

func (s *FriendService) SearchPage(ctx context.Context, viewer uuid.UUID, raw, cursor string, limit int) (*response.FriendSearchResponse, error) {
	query, err := search.ParseQuery(raw)
	if err != nil || len(query) > maxSearchQueryLen {
		return nil, repository.ErrSearchQueryTooLong
	}
	if query == "" {
		return nil, repository.ErrEmptySearch
	}
	if viewer == uuid.Nil || limit < 1 || limit > 50 || len(cursor) > 1024 {
		return nil, ErrInvalidSearchPage
	}
	sum := sha256.Sum256([]byte(query))
	scope := hex.EncodeToString(sum[:])
	var boundary *repository.FriendSearchBoundary
	if cursor != "" {
		data, err := base64.RawURLEncoding.DecodeString(cursor)
		var saved friendSearchCursor
		if err != nil || json.Unmarshal(data, &saved) != nil || saved.Viewer != viewer || saved.Scope != scope || saved.Boundary.ID == uuid.Nil || saved.Boundary.Rank < 0 || saved.Boundary.Rank > 4 || saved.Boundary.Similarity < 0 || saved.Boundary.Similarity > 1 {
			return nil, ErrInvalidSearchPage
		}
		boundary = &saved.Boundary
	}
	store, ok := s.directory.(friendSearchPageStore)
	if !ok {
		return nil, errors.New("friend search pagination unavailable")
	}
	rows, err := store.SearchPage(ctx, viewer, query, exactPhoneQuery(raw), boundary, limit+1)
	if err != nil {
		return nil, err
	}
	out := &response.FriendSearchResponse{Users: make([]response.FriendSearchHit, 0, min(len(rows), limit)), HasMore: len(rows) > limit}
	if out.HasMore {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		data, err := json.Marshal(friendSearchCursor{Viewer: viewer, Scope: scope, Boundary: repository.FriendSearchBoundary{Rank: last.Rank, Similarity: last.Similarity, UsernameKey: last.UsernameKey, ID: last.UserID}})
		if err != nil {
			return nil, err
		}
		out.NextCursor = base64.RawURLEncoding.EncodeToString(data)
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	relations, err := s.directory.Relations(ctx, viewer, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out.Users = append(out.Users, response.FriendSearchHit{UserID: row.UserID, Username: row.Username, DisplayName: displayName(row.DisplayName, row.Username), Relation: relationOf(viewer, relations[row.UserID])})
	}
	return out, nil
}
