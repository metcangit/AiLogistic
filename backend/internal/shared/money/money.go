package money

import (
	"errors"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	scale         = 2
	integerDigits = 10
)

var (
	decimalPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]{1,2})?$`)
	maximumRate    = decimal.New(999999999999, -scale)
	errRateFormat  = errors.New("rate must be a nonnegative decimal with at most two decimal places")
	errRateRange   = errors.New("rate must fit NUMERIC(12,2)")
)

// Parse reads a plain, nonnegative decimal string that fits NUMERIC(12,2).
func Parse(input string) (decimal.Decimal, error) {
	if !decimalPattern.MatchString(input) {
		return decimal.Zero, errRateFormat
	}
	whole, fraction, hasFraction := strings.Cut(input, ".")
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > integerDigits {
		return decimal.Zero, errRateRange
	}
	if whole == "" {
		whole = "0"
	}
	if hasFraction {
		whole += "." + fraction
	}
	return decimal.NewFromString(whole)
}

// Format returns a rate string with exactly two decimal places without rounding.
func Format(rate decimal.Decimal) (string, error) {
	if rate.IsNegative() || rate.Exponent() < -scale {
		return "", errRateFormat
	}
	if rate.IsZero() {
		return "0.00", nil
	}
	if rate.Exponent() >= integerDigits || rate.GreaterThan(maximumRate) {
		return "", errRateRange
	}
	return rate.StringFixed(scale), nil
}
