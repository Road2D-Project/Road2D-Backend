package repository

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
)

type FriendSearchBoundary struct {
	Rank        int       `json:"rank"`
	Similarity  float32   `json:"similarity"`
	UsernameKey string    `json:"username"`
	ID          uuid.UUID `json:"id"`
}

type FriendSearchCandidate struct {
	UserID      uuid.UUID
	Username    string
	DisplayName string
	Rank        int
	Similarity  float32
	UsernameKey string
}

// SearchPage applies ranking, keyset pagination and limit within PostgreSQL.
// Phone matches use equality only; numeric input never enters fuzzy matching.
func (r *FriendshipRepository) SearchPage(ctx context.Context, viewer uuid.UUID, keyword, phone string, key *FriendSearchBoundary, limit int) ([]FriendSearchCandidate, error) {
	const normalizedPhone = `CASE WHEN regexp_replace(number_phone,'[^0-9]','','g') ~ '^84[0-9]{9}$' THEN '0' || substring(regexp_replace(number_phone,'[^0-9]','','g') from 3) ELSE regexp_replace(number_phone,'[^0-9]','','g') END`
	query := `WITH candidates AS (
 SELECT id AS user_id, username, display_name, lower(username) AS username_key,
 road2d_search_text(username) AS uname, road2d_search_text(display_name) AS dname,
 (@phone <> '' AND ` + normalizedPhone + ` = @phone) AS phone_match,
 CASE WHEN @phone = '' AND char_length(@keyword) >= 3 THEN GREATEST(road2d_search_similarity(username,@keyword), road2d_search_similarity(display_name,@keyword)) ELSE 0 END AS score
 FROM users WHERE id <> @viewer
 ), ranked AS (
 SELECT user_id,username,display_name,username_key,
 CASE WHEN phone_match THEN 0 WHEN uname=@keyword OR dname=@keyword THEN 1
 WHEN left(uname,char_length(@keyword))=@keyword OR left(dname,char_length(@keyword))=@keyword THEN 2
 WHEN uname LIKE road2d_search_pattern(@keyword) ESCAPE '\' OR dname LIKE road2d_search_pattern(@keyword) ESCAPE '\' THEN 3 ELSE 4 END AS rank,
 CASE WHEN uname LIKE road2d_search_pattern(@keyword) ESCAPE '\' OR dname LIKE road2d_search_pattern(@keyword) ESCAPE '\' OR phone_match THEN 0 ELSE score END AS similarity
 FROM candidates WHERE phone_match OR uname LIKE road2d_search_pattern(@keyword) ESCAPE '\' OR dname LIKE road2d_search_pattern(@keyword) ESCAPE '\' OR score >= 0.3
 ) SELECT * FROM ranked WHERE true`
	args := []any{sql.Named("phone", phone), sql.Named("keyword", keyword), sql.Named("viewer", viewer), sql.Named("limit", limit)}
	if key != nil {
		query += ` AND (rank, -similarity, username_key, user_id) > (@rank, -CAST(@similarity AS real), @usernameKey, @id)`
		args = append(args, sql.Named("rank", key.Rank), sql.Named("similarity", key.Similarity), sql.Named("usernameKey", key.UsernameKey), sql.Named("id", key.ID))
	}
	query += ` ORDER BY rank, similarity DESC, username_key, user_id LIMIT @limit`
	var rows []FriendSearchCandidate
	err := r.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error
	return rows, err
}
