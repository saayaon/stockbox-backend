package security

import (
	"strings"
	"unicode/utf8"
)

// MinPasswordLength is the shortest password accepted.
const MinPasswordLength = 8

// MaxPasswordLength stops very long inputs from making hashing expensive.
const MaxPasswordLength = 128

// commonPasswords is a short deny list of the most used passwords. Extend it as needed.
var commonPasswords = map[string]struct{}{}

func init() {
	for _, p := range strings.Fields(`
		password password1 password123 12345678 123456789 1234567890 qwerty123 qwertyuiop
		11111111 00000000 abcd1234 iloveyou admin123 welcome1 letmein1 football baseball
		sunshine princess 87654321 asdfghjk zxcvbnm1 passw0rd p@ssw0rd changeme stockbox
		india123 abc12345 1q2w3e4r q1w2e3r4 superman trustno1 monkey123 dragon12 master12`) {
		commonPasswords[p] = struct{}{}
	}
}

// CheckPassword returns a reason the password is unacceptable, or "" when it is fine.
func CheckPassword(password, phone string) string {
	n := utf8.RuneCountInString(password)
	switch {
	case n < MinPasswordLength:
		return "must be at least 8 characters"
	case n > MaxPasswordLength:
		return "must be at most 128 characters"
	}
	if _, bad := commonPasswords[strings.ToLower(password)]; bad {
		return "is too common"
	}
	digits := strings.TrimPrefix(phone, "+")
	if digits != "" && (strings.Contains(password, digits) || (len(digits) >= 10 && strings.Contains(password, digits[len(digits)-10:]))) {
		return "must not contain the phone number"
	}
	return ""
}
