package projects

import (
	"testing"

	"wspr/ports"
)

// fakeProjectRepo is an in-memory ports.ProjectRepo, so operations are
// tested without Postgres. Embedding the port keeps it compiling as the port
// grows; give it the methods a test calls (one it lacks panics).
type fakeProjectRepo struct {
	ports.ProjectRepo
}

func TestNew(t *testing.T) {
	ops := New(Deps{Projects: &fakeProjectRepo{}})
	if ops == nil {
		t.Fatal("New returned nil")
	}
}
