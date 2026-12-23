// Package phone normalises phone numbers to E.164.
package phone

import (
	"errors"
	"strings"
)

// ErrInvalid is returned for a number that cannot be normalised.
var ErrInvalid = errors.New("invalid phone number")

// Normalize returns the number in E.164 form. A bare 10-digit number, or one with a
// leading 0, is taken as Indian (+91). Spaces, dashes, dots and brackets are ignored.
func Normalize(raw string) (string, error) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')':
		default:
			return "", ErrInvalid
		}
	}
	s := b.String()
	switch {
	case strings.HasPrefix(s, "+"):
	case strings.HasPrefix(s, "00"):
		s = "+" + s[2:]
	case len(s) == 11 && s[0] == '0':
		s = "+91" + s[1:]
	case len(s) == 10:
		s = "+91" + s
	case len(s) == 12 && strings.HasPrefix(s, "91"):
		s = "+" + s
	default:
		return "", ErrInvalid
	}
	digits := s[1:]
	if len(digits) < 8 || len(digits) > 15 || digits[0] == '0' {
		return "", ErrInvalid
	}
	if strings.HasPrefix(s, "+91") && (len(digits) != 12 || !strings.ContainsRune("6789", rune(digits[2]))) {
		return "", ErrInvalid
	}
	return s, nil
}
