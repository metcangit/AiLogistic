package money

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestParseAndFormat(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  string
	}{
		{input: "0", want: "0.00"},
		{input: "1250", want: "1250.00"},
		{input: "1250.5", want: "1250.50"},
		{input: "0007.05", want: "7.05"},
		{input: "9999999999.99", want: "9999999999.99"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			rate, err := Parse(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Format(rate)
			if err != nil || got != tt.want {
				t.Fatalf("Format(Parse(%q)) = %q, %v; want %q", tt.input, got, err, tt.want)
			}
		})
	}
}

func TestParseRejectsInvalidRates(t *testing.T) {
	for _, input := range []string{"", "-1.20", "-0.00", "1.234", "1.230", "10000000000.00", "1e3", "1,250.00", " 12.30 ", "1."} {
		t.Run(input, func(t *testing.T) {
			if _, err := Parse(input); err == nil {
				t.Fatalf("Parse(%q) succeeded", input)
			}
		})
	}
}

func TestFormatValidatesProgrammaticRates(t *testing.T) {
	for _, tt := range []struct {
		name string
		rate decimal.Decimal
		want string
	}{
		{name: "zero value", want: "0.00"},
		{name: "positive exponent", rate: decimal.New(1, 9), want: "1000000000.00"},
		{name: "negative", rate: decimal.New(-1, 0)},
		{name: "excess precision", rate: decimal.New(1234, -3)},
		{name: "out of range", rate: decimal.New(1, 10)},
		{name: "large exponent", rate: decimal.New(1, 1_000_000_000)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Format(tt.rate)
			if tt.want == "" {
				if err == nil {
					t.Fatalf("invalid rate formatted as %q", got)
				}
			} else if err != nil || got != tt.want {
				t.Fatalf("Format returned %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
