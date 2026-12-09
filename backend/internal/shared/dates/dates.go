package dates

import (
	"errors"
	"time"
)

// Parse reads a YYYY-MM-DD calendar date at midnight UTC.
func Parse(input string) (time.Time, error) {
	date, err := time.Parse(time.DateOnly, input)
	if err != nil || date.Year() < 1 {
		return time.Time{}, errors.New("date must be a valid calendar date in YYYY-MM-DD format")
	}
	return date, nil
}
