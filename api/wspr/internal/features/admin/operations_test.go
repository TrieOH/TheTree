package admin

import (
	"testing"

	"wspr/ports"
)

// fakeAdminRepo is an in-memory ports.AdminRepo, so operations are
// tested without Postgres. Embedding the port keeps it compiling as the port
// grows; give it the methods a test calls (one it lacks panics).
type fakeAdminRepo struct {
	ports.AdminRepo
}

func TestNew(t *testing.T) {
	ops := New(Deps{Admin: &fakeAdminRepo{}})
	if ops == nil {
		t.Fatal("New returned nil")
	}
}
