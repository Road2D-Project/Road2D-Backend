package service

import (
	"Road-To-Destination-BE/module/poll/model/request"
	"errors"
	"github.com/google/uuid"
	"strings"
	"testing"
	"time"
)

func validPollInput() request.CreatePollRequest {
	return request.CreatePollRequest{ClientMessageID: uuid.New(), Question: " Meeting time? ", EndsAt: time.Date(2030, 1, 1, 12, 0, 0, 123456000, time.UTC), Options: []request.TextOption{{Kind: "text", Label: " 07:00 "}, {Kind: "text", Label: "08:00"}}}
}
func TestCreateValidationRejectsUnsupportedOrDuplicateOptions(t *testing.T) {
	cases := []struct {
		name   string
		change func(*request.CreatePollRequest)
	}{
		{"missing operation", func(in *request.CreatePollRequest) { in.ClientMessageID = uuid.Nil }},
		{"missing deadline", func(in *request.CreatePollRequest) { in.EndsAt = time.Time{} }},
		{"blank question", func(in *request.CreatePollRequest) { in.Question = " \t " }},
		{"oversized question", func(in *request.CreatePollRequest) { in.Question = strings.Repeat("é", 501) }},
		{"one option", func(in *request.CreatePollRequest) { in.Options = in.Options[:1] }},
		{"too many options", func(in *request.CreatePollRequest) { in.Options = make([]request.TextOption, 11) }},
		{"destination deferred", func(in *request.CreatePollRequest) { in.Options[0].Kind = "destination" }},
		{"blank label", func(in *request.CreatePollRequest) { in.Options[0].Label = "\n " }},
		{"oversized label", func(in *request.CreatePollRequest) { in.Options[0].Label = strings.Repeat("é", 201) }},
		{"case and whitespace duplicate", func(in *request.CreatePollRequest) {
			in.Options[0].Label = "Meet   Here"
			in.Options[1].Label = " meet here "
		}},
		{"Unicode duplicate", func(in *request.CreatePollRequest) { in.Options[0].Label = "Café"; in.Options[1].Label = "CAFE\u0301" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validPollInput()
			tc.change(&in)
			if _, _, err := normalizeCreate(in); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("validation: %v", err)
			}
		})
	}
}
func TestCreateHashNormalizesTimezoneWithoutMutatingOptions(t *testing.T) {
	first := validPollInput()
	original := first.Options[0].Label
	normalized, hash, err := normalizeCreate(first)
	if err != nil || normalized.Options[0].Label != "07:00" || first.Options[0].Label != original {
		t.Fatalf("normalization mutated request: %v", err)
	}
	second := validPollInput()
	second.EndsAt = first.EndsAt.In(time.FixedZone("UTC+7", 7*3600))
	second.Question = "Meeting time?"
	second.Options[0].Label = "07:00"
	_, other, err := normalizeCreate(second)
	if err != nil || hash != other {
		t.Fatalf("equivalent retry changed hash: %v", err)
	}
}
