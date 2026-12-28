package models

import (
	"regexp"

	"IdentityX/gen/errs"
)

var handleFormat = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,37}[a-z0-9]$`)

// reservedHandles lists route segments and platform keywords that cannot be claimed
// as an actor handle or organization slug.
var reservedHandles = map[string]struct{}{
	"admin":         {},
	"api":           {},
	"auth":          {},
	"settings":      {},
	"me":            {},
	"organizations": {},
	"projects":      {},
	"profiles":      {},
	"invitations":   {},
	"notifications": {},
	"login":         {},
	"logout":        {},
	"register":      {},
	"setup":         {},
	"health":        {},
	"metrics":       {},
	"well-known":    {},
}

// CheckHandle checks that handle is an allowed ASCII handle (2–39 chars,
// lowercase letters, digits, hyphens, underscores, starting and ending with
// a letter or digit) and not a reserved word.
func CheckHandle(handle string) error {
	if !handleFormat.MatchString(handle) {
		return errs.ErrInvalidHandleFormat
	}
	if _, ok := reservedHandles[handle]; ok {
		return errs.ErrHandleReserved
	}
	return nil
}

// IsValid reports whether handle satisfies Validate.
func IsValid(handle string) bool {
	return CheckHandle(handle) == nil
}
