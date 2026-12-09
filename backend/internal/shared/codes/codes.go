package codes

import (
	"regexp"
	"strings"
)

const (
	USR = "USR"
	RTK = "RTK"
	CTY = "CTY"
	BRN = "BRN"
	UBR = "UBR"
	VTY = "VTY"
	CRR = "CRR"
	CRU = "CRU"
	VEH = "VEH"
	DRV = "DRV"
	BKR = "BKR"
	BKB = "BKB"
	BBR = "BBR"
	BKH = "BKH"
	STS = "STS"
	ADR = "ADR"
	CAR = "CAR"
	VTY = "VTY"
	VEH = "VEH"
	VCP = "VCP"
	BKR = "BKR"
	BID = "BID"
	BBR = "BBR"
	BCR = "BCR"
	BHS = "BHS"
)

var patterns = map[string]*regexp.Regexp{
	USR: regexp.MustCompile(`^` + USR + `-[0-9]{6,}$`),
	RTK: regexp.MustCompile(`^` + RTK + `-[0-9]{6,}$`),
	CTY: regexp.MustCompile(`^` + CTY + `-[0-9]{6,}$`),
	BRN: regexp.MustCompile(`^` + BRN + `-[0-9]{6,}$`),
	UBR: regexp.MustCompile(`^` + UBR + `-[0-9]{6,}$`),
	VTY: regexp.MustCompile(`^` + VTY + `-[0-9]{6,}$`),
	CRR: regexp.MustCompile(`^` + CRR + `-[0-9]{6,}$`),
	CRU: regexp.MustCompile(`^` + CRU + `-[0-9]{6,}$`),
	VEH: regexp.MustCompile(`^` + VEH + `-[0-9]{6,}$`),
	DRV: regexp.MustCompile(`^` + DRV + `-[0-9]{6,}$`),
	BKR: regexp.MustCompile(`^` + BKR + `-[0-9]{6,}$`),
	BKB: regexp.MustCompile(`^` + BKB + `-[0-9]{6,}$`),
	BBR: regexp.MustCompile(`^` + BBR + `-[0-9]{6,}$`),
	BKH: regexp.MustCompile(`^` + BKH + `-[0-9]{6,}$`),
}

// Validate reports whether code has the given known prefix and at least six digits.
func Validate(prefix, code string) bool {
	if _, known := prefixes[prefix]; !known {
		return false
	}
	suffix, ok := strings.CutPrefix(code, prefix+"-")
	return ok && digits.MatchString(suffix)
}
