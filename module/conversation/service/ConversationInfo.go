package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"unicode/utf8"

	"Road-To-Destination-BE/module/conversation/model"
	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/model/response"
	"github.com/google/uuid"
)

func (s *ConversationStateService) UpdateConversation(ctx context.Context, actor, id uuid.UUID, req request.UpdateConversationRequest) (*response.ConversationResponse, error) {
	if req.Name == nil && len(req.AvtURL) == 0 {
		return nil, ErrInvalidInput
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || strings.ContainsRune(name, '\x00') || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 255 {
			return nil, ErrInvalidInput
		}
		req.Name = &name
	}
	var avatar *string
	if len(req.AvtURL) > 0 && !bytes.Equal(bytes.TrimSpace(req.AvtURL), []byte("null")) {
		var value string
		if json.Unmarshal(req.AvtURL, &value) != nil {
			return nil, ErrInvalidInput
		}
		value = strings.TrimSpace(value)
		if value != "" {
			parsed, err := url.Parse(value)
			if err != nil || len(value) > 2048 || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil {
				return nil, ErrInvalidInput
			}
			avatar = &value
		}
	}
	var result response.ConversationResponse
	err := s.transaction(ctx, actor, id, func(tx ChatWrite) error {
		changed := false
		if req.Name != nil && !sameString(tx.Conversation.Name, req.Name) {
			tx.Conversation.Name, changed = req.Name, true
		}
		if len(req.AvtURL) > 0 && !sameString(tx.Conversation.AvtURL, avatar) {
			tx.Conversation.AvtURL, changed = avatar, true
		}
		if changed {
			if err := tx.Info.SaveConversationInfo(ctx); err != nil {
				return err
			}
			if err := tx.Events.AppendEvent(ctx, model.EventInfoUpdated, id, nil, model.ConversationEventPayload{UserID: &actor}); err != nil {
				return err
			}
		}
		row, err := tx.State.Summary(ctx)
		if err == nil {
			result = conversationResponse(*row)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func sameString(a, b *string) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
