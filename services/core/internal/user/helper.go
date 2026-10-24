package user

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	minPasswordRunes = 8
	maxPasswordBytes = 72
	maxDisplayRunes  = 100
)

var usernameRe = regexp.MustCompile(`^[a-z0-9_]{3,30}$`)

var reservedUsernames = map[string]bool{
	"admin": true, "root": true, "support": true, "system": true,
	"api": true, "me": true, "null": true, "undefined": true,
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > 254 {
		return "", invalid("email", "must be a valid email address")
	}

	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", invalid("email", "must be a valid email address")
	}
	return email, nil
}

func normalizeUsername(raw string) (string, error) {
	username := strings.ToLower(strings.TrimSpace(raw))
	if !usernameRe.MatchString(username) {
		return "", invalid("username", "must be 3-30 characters: letters, digits, underscore")
	}
	if reservedUsernames[username] {
		return "", invalid("username", "is reserved")
	}
	return username, nil
}

func validatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < minPasswordRunes {
		return invalid("password", "must be at least 8 characters")
	}
	if len(pw) > maxPasswordBytes { // bytes, not runes
		return invalid("password", "must be at most 72 bytes")
	}
	return nil
}

func normalizeDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if utf8.RuneCountInString(name) > maxDisplayRunes {
		return "", invalid("display_name", "must be at most 100 characters")
	}
	return name, nil
}
