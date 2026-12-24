package common

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

const DefaultLimit = 20
const MaxLimit = 50

type PageQuery struct {
	Cursor string
	Limit  int
}
type Boundary struct {
	CreatedAt time.Time `json:"at"`
	ID        uuid.UUID `json:"id"`
	SortValue *float64  `json:"sortValue,omitempty"`
}
type Page[T any] struct {
	Items      []T    `json:"items"`
	HasMore    bool   `json:"hasMore"`
	NextCursor string `json:"nextCursor,omitempty"`
}
type CursorCodec struct{ key []byte }
type cursor struct {
	Version  int      `json:"v"`
	Scope    string   `json:"scope"`
	Boundary Boundary `json:"key"`
}

// The domain-separated key reuses the configured access secret without making
// cursor signatures interchangeable with JWT signatures.
func NewCursorCodec(secret []byte) (*CursorCodec, error) {
	if len(secret) < 32 {
		return nil, ErrInvalidInput
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("road2d.social.cursor.v1"))
	return &CursorCodec{key: mac.Sum(nil)}, nil
}

func (c *CursorCodec) Encode(scope string, key Boundary) (string, error) {
	data, err := json.Marshal(cursor{Version: 1, Scope: scope, Boundary: key})
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, c.key)
	mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(data) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (c *CursorCodec) Decode(scope, token string) (*Boundary, error) {
	if token == "" {
		return nil, nil
	}
	if len(token) > 2048 {
		return nil, ErrInvalidCursor
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, ErrInvalidCursor
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrInvalidCursor
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidCursor
	}
	mac := hmac.New(sha256.New, c.key)
	mac.Write(data)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, ErrInvalidCursor
	}
	var saved cursor
	if json.Unmarshal(data, &saved) != nil || saved.Version != 1 || saved.Scope != scope || saved.Boundary.ID == uuid.Nil || saved.Boundary.CreatedAt.IsZero() {
		return nil, ErrInvalidCursor
	}
	return &saved.Boundary, nil
}

func ValidatePage(q PageQuery) error {
	if q.Limit < 1 || q.Limit > MaxLimit {
		return ErrInvalidInput
	}
	return nil
}

func MakePage[T any](codec *CursorCodec, scope string, items []T, limit int, key func(T) Boundary) (Page[T], error) {
	page := Page[T]{Items: items, HasMore: len(items) > limit}
	if page.Items == nil {
		page.Items = []T{}
	}
	if page.HasMore {
		page.Items = page.Items[:limit]
		var err error
		page.NextCursor, err = codec.Encode(scope, key(page.Items[len(page.Items)-1]))
		if err != nil {
			return Page[T]{}, err
		}
	}
	return page, nil
}
