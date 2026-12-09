package money

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/shopspring/decimal"
)

// Rate is a NUMERIC(12,2) amount. In JSON it is a string with two decimal places ("1250.00");
// in SQL it reads and writes NUMERIC through its text form, so no value passes through float64.
type Rate struct{ decimal.Decimal }

// NewRate parses a plain decimal string, as Parse does.
func NewRate(s string) (Rate, error) {
	d, err := Parse(s)
	return Rate{d}, err
}

// MustRate is for constants and tests.
func MustRate(s string) Rate {
	r, err := NewRate(s)
	if err != nil {
		panic(err)
	}
	return r
}

func (r Rate) MarshalJSON() ([]byte, error) {
	s, err := Format(r.Decimal)
	if err != nil {
		return nil, err
	}
	return json.Marshal(s)
}

// UnmarshalJSON accepts only a JSON string such as "1250.00".
func (r *Rate) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return errRateFormat
	}
	d, err := Parse(s)
	if err != nil {
		return err
	}
	r.Decimal = d
	return nil
}

func (r *Rate) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("scan rate: unexpected %T", src)
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return fmt.Errorf("scan rate: %w", err)
	}
	r.Decimal = d
	return nil
}

func (r Rate) Value() (driver.Value, error) { return Format(r.Decimal) }

// Positive reports whether the rate is above zero.
func (r Rate) Positive() bool { return r.Decimal.IsPositive() }
