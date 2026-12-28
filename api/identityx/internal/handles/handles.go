// Package handles validates unified profile handles shared by actors and
// organizations (slugs).
package handles

import (
	"IdentityX/gen/errs"
	"regexp"
)

var formatRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,37}[a-z0-9]$`)

// reserved lists route segments and platform keywords that cannot be claimed
// as an actor handle or organization slug.
var reserved = map[string]struct{}{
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

// Validate checks that handle is an allowed ASCII handle (2–39 chars,
// lowercase letters, digits, hyphens, underscores, starting and ending with
// a letter or digit) and not a reserved word.
func Validate(handle string) error {
	if !formatRe.MatchString(handle) {
		return errs.ErrInvalidHandleFormat
	}
	if _, ok := reserved[handle]; ok {
		return errs.ErrHandleReserved
	}
	return nil
}

// IsValid reports whether handle satisfies Validate.
func IsValid(handle string) bool {
	return Validate(handle) == nil
}
