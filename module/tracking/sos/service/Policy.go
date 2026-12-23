package service

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"Road-To-Destination-BE/utils/enum"
)

type Policy struct {
	BreakdownSeconds int
	AccidentSeconds  int
	HealthSeconds    int
	MaxSeconds       int
}

func DefaultPolicy() Policy { return Policy{900, 1800, 900, 86400} }

func PolicyFromEnv() (Policy, error) {
	p := DefaultPolicy()
	for key, value := range map[string]*int{
		"SOS_BREAKDOWN_TTL_SECONDS": &p.BreakdownSeconds, "SOS_ACCIDENT_TTL_SECONDS": &p.AccidentSeconds,
		"SOS_HEALTH_TTL_SECONDS": &p.HealthSeconds, "SOS_MAX_TTL_SECONDS": &p.MaxSeconds,
	} {
		if raw, ok := os.LookupEnv(key); ok {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				return p, fmt.Errorf("%s must be a positive integer", key)
			}
			*value = parsed
		}
	}
	if p.MaxSeconds < 1 || p.MaxSeconds > 86400 || p.BreakdownSeconds < 1 || p.BreakdownSeconds > p.MaxSeconds ||
		p.AccidentSeconds < 1 || p.AccidentSeconds > p.MaxSeconds || p.HealthSeconds < 1 || p.HealthSeconds > p.MaxSeconds {
		return p, fmt.Errorf("SOS TTL values must be positive, defaults must fit SOS_MAX_TTL_SECONDS, and the maximum cannot exceed 86400")
	}
	return p, nil
}

func (p Policy) duration(kind enum.SOSType, requested *int) (time.Duration, error) {
	seconds := 0
	switch kind {
	case enum.SOSTypeBreakdown:
		seconds = p.BreakdownSeconds
	case enum.SOSTypeAccident:
		seconds = p.AccidentSeconds
	case enum.SOSTypeHealth:
		seconds = p.HealthSeconds
	default:
		return 0, ErrInvalidInput
	}
	if requested != nil {
		seconds = *requested
	}
	if seconds < 1 || seconds > p.MaxSeconds {
		return 0, ErrInvalidInput
	}
	return time.Duration(seconds) * time.Second, nil
}
