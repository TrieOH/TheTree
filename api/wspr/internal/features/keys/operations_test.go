package keys

import (
	"testing"

	"wspr/ports"
)

// fakeKeyRepo is an in-memory ports.KeyRepo, so operations are
// tested without Postgres. Embedding the port keeps it compiling as the port
// grows; give it the methods a test calls (one it lacks panics).
type fakeKeyRepo struct {
	ports.KeyRepo
}

func TestNew(t *testing.T) {
	ops := New(Deps{Keys: &fakeKeyRepo{}})
	if ops == nil {
		t.Fatal("New returned nil")
	}
}
