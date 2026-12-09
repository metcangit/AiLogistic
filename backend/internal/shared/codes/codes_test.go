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
		{name: "city code", prefix: CTY, code: "CTY-000001", want: true},
		{name: "branch code", prefix: BRN, code: "BRN-000001", want: true},
		{name: "user branch code", prefix: UBR, code: "UBR-000001", want: true},
		{name: "status code", prefix: STS, code: "STS-000001", want: true},
		{name: "address code", prefix: ADR, code: "ADR-000001", want: true},
		{name: "carrier code", prefix: CAR, code: "CAR-000001", want: true},
		{name: "vehicle type code", prefix: VTY, code: "VTY-000001", want: true},
		{name: "vehicle code", prefix: VEH, code: "VEH-000001", want: true},
		{name: "vehicle capacity code", prefix: VCP, code: "VCP-000001", want: true},
		{name: "booking request code", prefix: BKR, code: "BKR-000001", want: true},
		{name: "booking bid code", prefix: BID, code: "BID-000001", want: true},
		{name: "booking bid response code", prefix: BBR, code: "BBR-000001", want: true},
		{name: "booking change request code", prefix: BCR, code: "BCR-000001", want: true},
		{name: "booking history code beyond six digits", prefix: BHS, code: "BHS-1000000", want: true},
		{name: "vehicle type and vehicle prefixes differ", prefix: VEH, code: "VTY-000001"},
		{name: "short booking history code", prefix: BHS, code: "BHS-00001"},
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
