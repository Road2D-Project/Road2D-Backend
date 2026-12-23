package service

import (
	"errors"
	"testing"
	"time"

	"Road-To-Destination-BE/utils/enum"
)

func TestSOSDurationDefaultsAndBounds(t *testing.T) {
	p := DefaultPolicy()
	for _, tc := range []struct {
		kind enum.SOSType
		want time.Duration
	}{
		{enum.SOSTypeBreakdown, 15 * time.Minute}, {enum.SOSTypeAccident, 30 * time.Minute}, {enum.SOSTypeHealth, 15 * time.Minute},
	} {
		got, err := p.duration(tc.kind, nil)
		if err != nil || got != tc.want {
			t.Fatalf("default %v: got=%v want=%v err=%v", tc.kind, got, tc.want, err)
		}
	}
	if got, err := p.duration(enum.SOSTypeHealth, new(60)); err != nil || got != time.Minute {
		t.Fatalf("custom duration: %v %v", got, err)
	}
	for _, value := range []int{-1, 0, 86401, int(^uint(0) >> 1)} {
		if _, err := p.duration(enum.SOSTypeHealth, &value); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("duration %d: %v", value, err)
		}
	}
	if _, err := p.duration(enum.SOSTypeUnknown, new(30)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown SOS accepted: %v", err)
	}
}

func TestSOSPolicyEnvironmentValidatesDefaultsAndMaximum(t *testing.T) {
	t.Setenv("SOS_BREAKDOWN_TTL_SECONDS", "60")
	t.Setenv("SOS_ACCIDENT_TTL_SECONDS", "120")
	t.Setenv("SOS_HEALTH_TTL_SECONDS", "90")
	t.Setenv("SOS_MAX_TTL_SECONDS", "300")
	p, err := PolicyFromEnv()
	if err != nil || p.BreakdownSeconds != 60 || p.AccidentSeconds != 120 || p.HealthSeconds != 90 || p.MaxSeconds != 300 {
		t.Fatalf("policy=%+v err=%v", p, err)
	}
	for _, value := range []string{"", "oops", "0", "-1", "301"} {
		t.Setenv("SOS_HEALTH_TTL_SECONDS", value)
		if _, err := PolicyFromEnv(); err == nil {
			t.Fatalf("invalid health default %q accepted", value)
		}
	}
	t.Setenv("SOS_HEALTH_TTL_SECONDS", "90")
	t.Setenv("SOS_MAX_TTL_SECONDS", "86401")
	if _, err := PolicyFromEnv(); err == nil {
		t.Fatal("unbounded maximum accepted")
	}
}
