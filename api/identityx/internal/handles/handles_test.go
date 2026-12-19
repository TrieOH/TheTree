package handles

import (
	"errors"
	"strings"
	"testing"

	"IdentityX/errs"
)

func TestValidateValid(t *testing.T) {
	valid := []string{
		"ab",
		"a1",
		"09",
		"trieoh-labs",
		"jane_doe",
		"a-b_c-1",
		strings.Repeat("a", 39),
	}
	for _, h := range valid {
		err := Validate(h)
		if err != nil {
			t.Errorf("Validate(%q) = %v; want nil", h, err)
		}
	}
}

func TestValidateInvalidFormat(t *testing.T) {
	invalid := []string{
		"",
		"a",
		strings.Repeat("a", 40),
		"Jane",
		"TRIEOH",
		"-abc",
		"abc-",
		"_abc",
		"abc_",
		"jane@example.com",
		"jane doe",
		"josé",
		"a.b",
		"a/b",
	}
	for _, h := range invalid {
		err := Validate(h)
		if !errors.Is(err, errs.ErrInvalidHandleFormat) {
			t.Errorf("Validate(%q) = %v; want ErrInvalidHandleFormat", h, err)
		}
	}
}

func TestValidateReserved(t *testing.T) {
	words := []string{
		"admin", "api", "auth", "settings", "me", "organizations",
		"projects", "profiles", "invitations", "notifications",
		"login", "logout", "register", "setup", "health", "metrics",
		"well-known",
	}
	for _, w := range words {
		err := Validate(w)
		if !errors.Is(err, errs.ErrHandleReserved) {
			t.Errorf("Validate(%q) = %v; want ErrHandleReserved", w, err)
		}
	}
}
