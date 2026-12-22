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
