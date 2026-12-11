package config

import (
	"strings"
	"testing"
	"time"
)

func TestBookingExpirySchedule(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/logistics")
	t.Setenv("JWT_SECRET", strings.Repeat("x", 32))

	for _, tc := range []struct {
		name, interval, secret string
		want                   time.Duration
		wantError              string
	}{
		{name: "default schedule", want: time.Minute},
		{name: "custom schedule", interval: "30s", want: 30 * time.Second},
		{name: "external cron", interval: "0", secret: strings.Repeat("x", 24)},
		{name: "external cron needs a secret", interval: "0", wantError: "INTERNAL_SECRET is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("BID_EXPIRY_EVERY", tc.interval)
			t.Setenv("INTERNAL_SECRET", tc.secret)

			cfg, err := Load()
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("Load() error = %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Bid.ExpiryEvery != tc.want {
				t.Fatalf("expiry interval = %v, want %v", cfg.Bid.ExpiryEvery, tc.want)
			}
		})
	}
}
