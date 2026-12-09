package timezone

import (
	"time"
	_ "time/tzdata"
)

// ToBranchLocal converts an instant for display. An invalid timezone uses UTC.
func ToBranchLocal(t time.Time, tz string) time.Time {
	if tz == "" || tz == "Local" {
		return t.UTC()
	}
	location, err := time.LoadLocation(tz)
	if err != nil {
		return t.UTC()
	}
	return t.In(location)
}
