package crypto

import (
	"errors"
	"testing"
)

func TestHashVerify(t *testing.T) {
	h, err := Hash("Passw0rd!", Default)
	if err != nil {
		t.Fatal(err)
	}
	err = Verify("Passw0rd!", h)
	if err != nil {
		t.Fatalf("right password: %v", err)
	}
	err = Verify("wrong", h)
	if !errors.Is(err, ErrMismatch) {
		t.Fatalf("wrong password: %v, want ErrMismatch", err)
	}
}

func TestNeedsRehash(t *testing.T) {
	current, err := Hash("Passw0rd!", Default)
	if err != nil {
		t.Fatal(err)
	}
	old := Params{Memory: 128 * 1024, Iterations: 4, Parallelism: 4, SaltLength: 16, KeyLength: 32}
	legacy, err := Hash("Passw0rd!", old)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		encoded string
		want    bool
	}{
		"current params": {current, false},
		"old params":     {legacy, true},
		"unreadable":     {"not-a-hash", true},
	} {
		if got := NeedsRehash(c.encoded, Default); got != c.want {
			t.Errorf("%s: NeedsRehash = %v, want %v", name, got, c.want)
		}
	}
	// An old hash still verifies: its parameters travel with it.
	err = Verify("Passw0rd!", legacy)
	if err != nil {
		t.Fatalf("old hash: %v", err)
	}
}
