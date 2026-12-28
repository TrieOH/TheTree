// Package names checks the names people pick: owners' handles, and projects'
// and environments' slugs.
package names

import (
	"regexp"
	"slices"

	"wspr/gen/errs"
)

// The same format as IdentityX's handles (ADR-0026). Nothing in it needs
// escaping in a URL, and a slash can't appear, so owner/project is never
// ambiguous.
var format = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,37}[a-z0-9]$`)

// Handles that would read as part of WSPR itself, or as a page of its later
// web UI.
var reserved = []string{
	"account", "admin", "api", "auth", "bundle", "docs", "environments",
	"health", "idx", "invites", "keys", "login", "logout", "me", "new", "orgs",
	"owners", "projects", "secrets", "settings", "setup", "signup", "support",
	"trieoh", "users", "wspr",
}

func CheckHandle(handle string) error {
	if !format.MatchString(handle) {
		return errs.ErrInvalidHandle
	}
	if slices.Contains(reserved, handle) {
		return errs.ErrHandleReserved
	}
	return nil
}

func CheckSlug(slug string) error {
	if !format.MatchString(slug) {
		return errs.ErrInvalidSlug
	}
	return nil
}
