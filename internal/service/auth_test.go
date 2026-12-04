package service

import (
	"context"
	"strings"
	"testing"

	"dateme/internal/config"
)

func TestRegistrationPasswordBounds(t *testing.T) {
	s := New(nil, config.Config{}, nil)
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		password string
		valid    bool
	}{
		{"five characters", strings.Repeat("\u00e9", 5), false},
		{"six ASCII characters", "abc123", true},
		{"six Unicode code points", strings.Repeat("\U0001f600", 6), true},
		{"256 bytes", strings.Repeat("\u00e9", 128), true},
		{"over 256 bytes", strings.Repeat("\u00e9", 128) + "a", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hash, err := s.hashPassword(ctx, tc.password)
			if !tc.valid {
				wantCode(t, err, "invalid_password")
				return
			}
			must(t, err)
			if !s.passwordMatches(ctx, tc.password, hash) {
				t.Fatal("accepted password does not match its hash")
			}
		})
	}
}
