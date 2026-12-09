package emailaddr

import (
	"net/mail"
	"strings"
)

func Normalize(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func Valid(email string) bool {
	if len(email) > 254 {
		return false
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}
