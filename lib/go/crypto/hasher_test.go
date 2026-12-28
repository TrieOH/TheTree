package crypto

import (
	"strings"
	"testing"
)

// IdentityX stores these hashes, of people it banned or whose account is gone.
// They were made by the code this came from: one that changes means nobody
// stored before is recognized again.
func TestHashesNeverChange(t *testing.T) {
	h, err := NewHasher(strings.Repeat("ab", 32), "identityx/keyedhash/v1")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := h.Email(" Ana@Example.com "), "v1:7e7f2cbd447e4f619c9264f452e045a2e41234a316bdda8e3f066fe63698a7bb"; got != want {
		t.Errorf("Email = %s, want %s", got, want)
	}
	if got, want := h.Identity("google", "1234567890"), "v1:6db54092e01d7ab1d628caf6905c61ec1cb0743ab2566badf4cce5be3ea27b57"; got != want {
		t.Errorf("Identity = %s, want %s", got, want)
	}
	other, err := NewHasher(strings.Repeat("ab", 32), "someone else")
	if err != nil {
		t.Fatal(err)
	}
	if other.Email("ana@example.com") == h.Email("ana@example.com") {
		t.Error("another label made the same hash")
	}
	for _, key := range []string{"zz", "abab"} {
		_, err := NewHasher(key, "x")
		if err == nil {
			t.Errorf("master key %q was taken", key)
		}
	}
}
