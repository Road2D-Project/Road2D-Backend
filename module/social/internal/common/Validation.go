package common

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

func Text(raw string, maximum int) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", ErrInvalidInput
	}
	text := strings.TrimSpace(raw)
	if utf8.RuneCountInString(text) > maximum {
		return "", ErrInvalidInput
	}
	return text, nil
}

func RequestHash(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}
