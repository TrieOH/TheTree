package authz_test

import (
	"context"
	"testing"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/fields"
	"Informd/internal/features/forms"
	"Informd/internal/features/namespaces"
	"Informd/internal/features/steps"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/stretchr/testify/require"
)

type accessEnv struct {
	db     *db.DB
	forms  *forms.Operations
	ns     *namespaces.Operations
	steps  *steps.Operations
	fields *fields.Operations
}

func newAccessEnv(t *testing.T) accessEnv {
	t.Helper()
	pool := testdb.Postgres(t, "../../../db/migrations")
	queries := db.NewDB(pool)
	az := authz.New(queries)
	return accessEnv{
		db:     queries,
		forms:  forms.New(forms.Deps{DB: queries, Authz: az}),
		ns:     namespaces.New(namespaces.Deps{DB: queries, Authz: az}),
		steps:  steps.New(steps.Deps{DB: queries, Authz: az}),
		fields: fields.New(fields.Deps{DB: queries, Authz: az}),
	}
}

func as(userID uuid.UUID) context.Context {
	return idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: userID}})
}

// caller is who ctx is as: what the generated handlers pass.
func caller(ctx context.Context) *idx.Identity {
	ident, _ := idx.RequireIdentity(ctx)
	return ident
}

func TestFieldOperationsRejectOtherForms(t *testing.T) {
	e := newAccessEnv(t)
	victim, attacker := as(uuid.New()), as(uuid.New())

	vf, err := e.forms.CreateForm(victim, caller(victim), "victim", nil)
	require.NoError(t, err)
	vs, err := e.steps.CreateStep(victim, models.CreateFormStepInput{FormID: vf.ID, Title: "step", PositionHint: 1})
	require.NoError(t, err)
	input := models.CreateFieldInput{
		FormID: vf.ID, StepID: vs.ID, Key: "secret", Title: "Secret", PositionHint: 1, Type: models.FieldTypeSelect,
		SelectConfig: &models.CreateFieldSelectConfigRequest{
			Behaviour: "dropdown-radio", ValueType: "string", Options: []map[string]any{{"label": "A", "value": "a"}},
		},
	}
	vfield, err := e.fields.CreateField(victim, input)
	require.NoError(t, err)

	af, err := e.forms.CreateForm(attacker, caller(attacker), "attacker", nil)
	require.NoError(t, err)
	as1, err := e.steps.CreateStep(attacker, models.CreateFormStepInput{FormID: af.ID, Title: "step", PositionHint: 1})
	require.NoError(t, err)

	edit := []models.UpdateFieldRequest{{
		ID: vfield.ID, Key: "hacked", Title: "Hacked", PositionHint: 1, Type: models.FieldTypeString,
	}}
	config := models.EditSelectConfigInput{
		FieldID: vfield.ID, Behaviour: "dropdown-radio", ValueType: "string", Options: []map[string]any{{"label": "X", "value": "x"}},
	}

	_, err = e.fields.ListFields(attacker, af.ID, vs.ID)
	require.ErrorIs(t, err, errs.ErrStepNotFound)
	stolen := input
	stolen.FormID, stolen.Key = af.ID, "injected"
	_, err = e.fields.CreateField(attacker, stolen)
	require.ErrorIs(t, err, errs.ErrStepNotFound)
	require.ErrorIs(t, e.fields.BulkEditFields(attacker, af.ID, vs.ID, edit), errs.ErrStepNotFound)

	// neither the victim's step nor one of the attacker's own reaches the field
	for _, stepID := range []uuid.UUID{vs.ID, as1.ID} {
		require.ErrorIs(t, e.fields.DeleteField(attacker, af.ID, stepID, vfield.ID), errs.ErrFieldNotFound)
		_, err = e.fields.GetSelectConfig(attacker, af.ID, stepID, vfield.ID)
		require.ErrorIs(t, err, errs.ErrFieldNotFound)
		_, err = e.fields.EditSelectConfig(attacker, af.ID, stepID, config)
		require.ErrorIs(t, err, errs.ErrFieldNotFound)
	}

	list, err := e.fields.ListFields(victim, vf.ID, vs.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "secret", list[0].Key)

	// the form's own owner keeps every operation
	_, err = e.fields.GetSelectConfig(victim, vf.ID, vs.ID, vfield.ID)
	require.NoError(t, err)
	_, err = e.fields.EditSelectConfig(victim, vf.ID, vs.ID, config)
	require.NoError(t, err)
	edit[0].Key, edit[0].Type = "renamed", models.FieldTypeSelect
	require.NoError(t, e.fields.BulkEditFields(victim, vf.ID, vs.ID, edit))
	require.NoError(t, e.fields.DeleteField(victim, vf.ID, vs.ID, vfield.ID))
}

func TestFormMembers(t *testing.T) {
	e := newAccessEnv(t)
	ownerID, adminID, coOwnerID, memberID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	owner, admin := as(ownerID), as(adminID)

	f, err := e.forms.CreateForm(owner, caller(owner), "form", nil)
	require.NoError(t, err)
	add := func(ctx context.Context, userID uuid.UUID, role models.FormMemberRole) error {
		return e.forms.AddFormMember(ctx, caller(ctx), models.AddFormMemberInput{FormID: f.ID, UserID: userID, Role: role})
	}
	remove := func(ctx context.Context, userID uuid.UUID) error {
		return e.forms.RemoveFormMember(ctx, caller(ctx), models.RemoveFormMemberInput{FormID: f.ID, UserID: userID})
	}

	require.NoError(t, add(owner, adminID, models.FormMemberRoleAdmin))
	require.ErrorIs(t, add(admin, coOwnerID, models.FormMemberRoleOwner), libauthz.ErrInsufficientRole)
	require.NoError(t, add(owner, coOwnerID, models.FormMemberRoleOwner))
	require.NoError(t, add(admin, memberID, models.FormMemberRoleMember))
	require.ErrorIs(t, add(admin, memberID, models.FormMemberRoleMember), errs.ErrAlreadyFormMember)

	require.ErrorIs(t, remove(admin, ownerID), errs.ErrRemoveFormOwner)
	require.ErrorIs(t, remove(admin, coOwnerID), libauthz.ErrInsufficientRole)
	require.ErrorIs(t, remove(admin, uuid.New()), errs.ErrNotFormMember)

	require.NoError(t, remove(admin, memberID))
	formMember, err := e.db.GetFormMember(context.Background(), db.GetFormMemberParams{UserID: memberID, FormID: f.ID})
	require.NoError(t, err)
	require.Nil(t, formMember)
	require.NoError(t, remove(owner, coOwnerID))
}

func TestNamespaceMembers(t *testing.T) {
	e := newAccessEnv(t)
	ownerID, adminID, coOwnerID, memberID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	owner, admin := as(ownerID), as(adminID)

	ns, err := e.ns.CreateNamespace(owner, caller(owner), "access-"+uuid.New().String())
	require.NoError(t, err)
	add := func(ctx context.Context, userID uuid.UUID, role models.NamespaceMemberRole) error {
		return e.ns.AddNamespaceMember(ctx, caller(ctx), models.AddNamespaceMemberInput{NamespaceID: ns.ID, UserID: userID, Role: role})
	}
	remove := func(ctx context.Context, userID uuid.UUID) error {
		return e.ns.RemoveNamespaceMember(ctx, models.RemoveNamespaceMemberInput{NamespaceID: ns.ID, UserID: userID})
	}

	require.NoError(t, add(owner, adminID, models.NamespaceMemberRoleAdmin))
	require.ErrorIs(t, add(admin, coOwnerID, models.NamespaceMemberRoleOwner), libauthz.ErrInsufficientRole)
	require.NoError(t, add(owner, coOwnerID, models.NamespaceMemberRoleOwner))
	require.NoError(t, add(admin, memberID, models.NamespaceMemberRoleMember))

	require.ErrorIs(t, remove(admin, ownerID), errs.ErrRemoveNamespaceOwner)
	require.ErrorIs(t, remove(as(coOwnerID), ownerID), errs.ErrRemoveNamespaceOwner)
	require.ErrorIs(t, remove(admin, coOwnerID), libauthz.ErrInsufficientRole)
	member, err := e.db.GetNamespaceMember(context.Background(), db.GetNamespaceMemberParams{UserID: ownerID, NamespaceID: ns.ID})
	require.NoError(t, err)
	require.NotNil(t, member)

	require.NoError(t, remove(admin, memberID))
	member, err = e.db.GetNamespaceMember(context.Background(), db.GetNamespaceMemberParams{UserID: memberID, NamespaceID: ns.ID})
	require.NoError(t, err)
	require.Nil(t, member)
	require.NoError(t, remove(owner, coOwnerID))
}
