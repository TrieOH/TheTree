package keyedhash

import (
	"strings"
	"testing"
)

func newHasher(t *testing.T, digit string) *Hasher {
	t.Helper()
	h, err := New(strings.Repeat(digit, 64))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestEmail(t *testing.T) {
	h := newHasher(t, "a")
	got := h.Email("Person@Example.com ")
	if got != h.Email("person@example.com") {
		t.Error("case and spaces must not change the hash")
	}
	if got == h.Email("other@example.com") {
		t.Error("two emails share a hash")
	}
	if got == newHasher(t, "b").Email("person@example.com") {
		t.Error("the hash doesn't depend on the key")
	}
	if h.sum("other", "person@example.com") == h.Email("person@example.com") {
		t.Error("kinds of value must not match each other")
	}
	// Stored hashes must keep matching: this value never changes for v1.
	const want = "v1:b824535e39afeef272e5e81db0f763f296e33fc38c01ed17548a831848639705"
	if got != want {
		t.Errorf("hash = %s, want %s: stored hashes would stop matching", got, want)
	}
}

func TestNewRefusesABadKey(t *testing.T) {
	for _, key := range []string{"", "abcd", "not hex", strings.Repeat("a", 66)} {
		_, err := New(key)
		if err == nil {
			t.Errorf("New(%q) must fail", key)
		}
	}
}

func TestIdentity(t *testing.T) {
	h := newHasher(t, "a")
	got := h.Identity("google", "12345")
	for name, other := range map[string]string{
		"another provider": h.Identity("github", "12345"),
		"another subject":  h.Identity("google", "12346"),
		"a shifted split":  h.Identity("google1", "2345"),
		"an email":         h.Email("12345"),
	} {
		if got == other {
			t.Errorf("%s shares the hash", name)
		}
	}
	// Bans keep these: the value never changes for v1.
	const want = "v1:9e5610b6ac5ef9809bd7eaa0c7a8f3ba2645426deb15c78b436f35dcbf2bcdad"
	if got != want {
		t.Errorf("hash = %s, want %s: stored hashes would stop matching", got, want)
	}
}
