package timezone

import (
	"testing"
	"time"
)

func TestToBranchLocal(t *testing.T) {
	for _, tt := range []struct {
		name, zone, local string
		instant           time.Time
	}{
		{"before spring DST", "America/New_York", "2025-03-09T01:59:00-05:00", time.Date(2025, 3, 9, 6, 59, 0, 0, time.UTC)},
		{"after spring DST", "America/New_York", "2025-03-09T03:00:00-04:00", time.Date(2025, 3, 9, 7, 0, 0, 0, time.UTC)},
		{"Kolkata", "Asia/Kolkata", "2025-03-09T12:30:00+05:30", time.Date(2025, 3, 9, 7, 0, 0, 0, time.UTC)},
		{"unknown zone", "Unknown/Zone", "2025-03-09T07:00:00Z", time.Date(2025, 3, 9, 7, 0, 0, 0, time.UTC)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			local := ToBranchLocal(tt.instant, tt.zone)
			if local.Format(time.RFC3339) != tt.local || !local.Equal(tt.instant) {
				t.Fatalf("got %s, want %s at the same instant", local.Format(time.RFC3339), tt.local)
			}
		})
	}
}
