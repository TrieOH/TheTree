package api_keys

import (
	"errors"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

func TestListAPIKeysRequiresAdmin(t *testing.T) {
	project := projectFixture()
	for _, tc := range []struct {
		name string
		role models.ProjectRole
	}{
		{"non-member", ""},
		{"member", models.ProjectRoleMember},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := newTestOps(t, project, tc.role)
			_, err := o.ops.ListAPIKeys(ctxAs(uuid.New()), project.ID)
			if !errors.Is(err, libauthz.ErrInsufficientRole) {
				t.Fatalf("expected insufficient role, got %v", err)
			}
		})
	}
}

func TestListAPIKeysAdminReturnsKeys(t *testing.T) {
	project := projectFixture()
	o := newTestOps(t, project, models.ProjectRoleAdmin)
	want := []models.APIKey{
		{ID: uuid.New(), SubjectID: uuid.New(), ProjectID: &project.ID, Name: "Univents Production"},
	}
	mock.When(o.apiKeys.ListByProject(mock.AnyContext(), mock.Equal(project.ID))).
		ThenReturn(want, nil)

	got, err := o.ops.ListAPIKeys(ctxAs(uuid.New()), project.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].ID != want[0].ID {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRevokeAPIKeyRequiresAdmin(t *testing.T) {
	project := projectFixture()
	o := newTestOps(t, project, models.ProjectRoleMember)

	err := o.ops.RevokeAPIKey(ctxAs(uuid.New()), project.ID, uuid.New())
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("expected insufficient role, got %v", err)
	}
}

func TestRevokeAPIKeyAdminPasses(t *testing.T) {
	project := projectFixture()
	keyID := uuid.New()
	o := newTestOps(t, project, models.ProjectRoleAdmin)
	mock.When(o.apiKeys.RevokeByProject(mock.AnyContext(), mock.Equal(project.ID), mock.Equal(keyID))).
		ThenReturn(&models.APIKey{ID: keyID, ProjectID: &project.ID}, nil)

	err := o.ops.RevokeAPIKey(ctxAs(uuid.New()), project.ID, keyID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRevokeAPIKeyNotFound(t *testing.T) {
	project := projectFixture()
	keyID := uuid.New()
	o := newTestOps(t, project, models.ProjectRoleAdmin)
	mock.When(o.apiKeys.RevokeByProject(mock.AnyContext(), mock.Equal(project.ID), mock.Equal(keyID))).
		ThenReturn((*models.APIKey)(nil), errs.ErrAPIKeyNotFound)

	err := o.ops.RevokeAPIKey(ctxAs(uuid.New()), project.ID, keyID)
	if !errors.Is(err, errs.ErrAPIKeyNotFound) {
		t.Fatalf("expected ErrAPIKeyNotFound, got %v", err)
	}
}
