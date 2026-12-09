package dates

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		input string
		valid bool
	}{
		{input: "2026-12-09", valid: true},
		{input: "2000-02-29", valid: true},
		{input: "0001-01-01", valid: true},
		{input: "0000-01-01"},
		{input: "1900-02-29"},
		{input: "2025-02-29"},
		{input: "2026-04-31"},
		{input: "2026-13-01"},
		{input: "2026-12-00"},
		{input: "2026-2-09"},
		{input: "2026-12-9"},
		{input: "2026-12-09T00:00:00Z"},
		{input: "2026-12-09 "},
		{input: ""},
	} {
		t.Run(tt.input, func(t *testing.T) {
			date, err := Parse(tt.input)
			if !tt.valid {
				if err == nil {
					t.Fatalf("Parse(%q) succeeded", tt.input)
				}
				return
			}
			if err != nil || date.Location() != time.UTC || date.Format(time.RFC3339) != tt.input+"T00:00:00Z" {
				t.Fatalf("Parse(%q) = %v, %v; want midnight UTC", tt.input, date, err)
			}
		})
	}
}
