package codes

import "regexp"

const (
	USR = "USR"
	RTK = "RTK"
	CTY = "CTY"
	BRN = "BRN"
	UBR = "UBR"
)

var patterns = map[string]*regexp.Regexp{
	USR: regexp.MustCompile(`^` + USR + `-[0-9]{6,}$`),
	RTK: regexp.MustCompile(`^` + RTK + `-[0-9]{6,}$`),
	CTY: regexp.MustCompile(`^` + CTY + `-[0-9]{6,}$`),
	BRN: regexp.MustCompile(`^` + BRN + `-[0-9]{6,}$`),
	UBR: regexp.MustCompile(`^` + UBR + `-[0-9]{6,}$`),
}

// Validate reports whether code has the given known prefix and at least six digits.
func Validate(prefix, code string) bool {
	pattern := patterns[prefix]
	return pattern != nil && pattern.MatchString(code)
}
