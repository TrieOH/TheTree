package api_keys

import (
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

func TestListAPIKeysRequiresAdmin(t *testing.T) {
	for _, tc := range []struct {
		name string
		role models.ProjectRole
	}{
		{"non-member", ""},
		{"member", models.ProjectRoleMember},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, tc.role)
			_, err := f.ops.ListAPIKeys(f.ctx, f.project.ID)
			if !errors.Is(err, libauthz.ErrInsufficientRole) {
				t.Fatalf("expected insufficient role, got %v", err)
			}
		})
	}
}

func TestListAPIKeysAdminReturnsKeys(t *testing.T) {
	f := newFixture(t, models.ProjectRoleAdmin)
	created, err := f.create(nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := f.ops.ListAPIKeys(f.ctx, f.project.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].ID != created.Key.ID {
		t.Fatalf("got %v, want %v", got, created.Key)
	}
}

func TestRevokeAPIKeyRequiresAdmin(t *testing.T) {
	f := newFixture(t, models.ProjectRoleMember)

	err := f.ops.RevokeAPIKey(f.ctx, f.project.ID, uuid.New())
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected insufficient role, got %v", err)
	}
}

func TestRevokeAPIKeyAdminPasses(t *testing.T) {
	f := newFixture(t, models.ProjectRoleAdmin)
	created, err := f.create(nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	err = f.ops.RevokeAPIKey(f.ctx, f.project.ID, created.Key.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	listed, err := f.ops.ListAPIKeys(f.ctx, f.project.ID)
	if err != nil || len(listed) != 1 || listed[0].RevokedAt == nil {
		t.Fatalf("listed %v, %v; want the key, revoked", listed, err)
	}
}

func TestRevokeAPIKeyNotFound(t *testing.T) {
	f := newFixture(t, models.ProjectRoleAdmin)

	err := f.ops.RevokeAPIKey(f.ctx, f.project.ID, uuid.New())
	if !errors.Is(err, errs.ErrAPIKeyNotFound) {
		t.Fatalf("expected ErrAPIKeyNotFound, got %v", err)
	}
}
