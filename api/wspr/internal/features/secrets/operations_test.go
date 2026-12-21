package secrets

import (
	"testing"

	"wspr/ports"
)

// fakeSecretRepo is an in-memory ports.SecretRepo, so operations are
// tested without Postgres. Embedding the port keeps it compiling as the port
// grows; give it the methods a test calls (one it lacks panics).
type fakeSecretRepo struct {
	ports.SecretRepo
}

func TestNew(t *testing.T) {
	ops := New(Deps{Secrets: &fakeSecretRepo{}})
	if ops == nil {
		t.Fatal("New returned nil")
	}
}
