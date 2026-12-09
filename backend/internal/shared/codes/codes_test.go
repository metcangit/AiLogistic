package codes

import "testing"

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		code   string
		want   bool
	}{
		{name: "user code", prefix: USR, code: "USR-000001", want: true},
		{name: "refresh token code", prefix: RTK, code: "RTK-000001", want: true},
		{name: "more than six digits", prefix: USR, code: "USR-1000000", want: true},
		{name: "wrong prefix", prefix: RTK, code: "USR-000001"},
		{name: "unknown prefix", prefix: "ORD", code: "ORD-000001"},
		{name: "empty prefix", code: "-000001"},
		{name: "empty code", prefix: USR},
		{name: "short code", prefix: USR, code: "USR-00001"},
		{name: "lowercase prefix", prefix: USR, code: "usr-000001"},
		{name: "non-digit", prefix: USR, code: "USR-00000a"},
		{name: "non-ASCII digits", prefix: USR, code: "USR-１２３４５６"},
		{name: "leading space", prefix: USR, code: " USR-000001"},
		{name: "trailing newline", prefix: USR, code: "USR-000001\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Validate(tt.prefix, tt.code); got != tt.want {
				t.Errorf("Validate(%q, %q) = %t, want %t", tt.prefix, tt.code, got, tt.want)
			}
		})
	}
}
