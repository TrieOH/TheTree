package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"uuid"

	"Informd/errs"
	"Informd/internal/authz"
	"Informd/internal/features/fields"
	"Informd/internal/features/forms"
	"Informd/internal/features/namespaces"
	"Informd/internal/features/steps"
	"Informd/internal/sqlc"
	"Informd/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"

	"github.com/stretchr/testify/require"
)

type accessEnv struct {
	formsRepo *forms.Repo
	nsRepo    *namespaces.Repo
	forms     *forms.Operations
	ns        *namespaces.Operations
	steps     *steps.Operations
	fields    *fields.Operations
}

func newAccessEnv(t *testing.T) accessEnv {
	t.Helper()
	db := testdb.Postgres(t, "../../db/migrations")
	q := sqlc.New(db)
	tx := database.NewPGXTxRunner(db)
	formsRepo, nsRepo := forms.NewRepo(q), namespaces.NewRepo(q)
	stepsRepo, fieldsRepo := steps.NewRepo(q), fields.NewRepo(q)
	az := authz.New(formsRepo, nsRepo)
	return accessEnv{
		formsRepo: formsRepo,
		nsRepo:    nsRepo,
		forms:     forms.New(forms.Deps{Forms: formsRepo, Steps: stepsRepo, Namespaces: nsRepo, Fields: fieldsRepo, Authz: az, Tx: tx}),
		ns:        namespaces.New(namespaces.Deps{Forms: formsRepo, Steps: stepsRepo, Namespaces: nsRepo, Fields: fieldsRepo, Authz: az, Tx: tx}),
		steps:     steps.New(steps.Deps{Forms: formsRepo, Steps: stepsRepo, Namespaces: nsRepo, Authz: az}),
		fields:    fields.New(fields.Deps{Forms: formsRepo, Steps: stepsRepo, Fields: fieldsRepo, Namespaces: nsRepo, Authz: az, Tx: tx}),
	}
}

func as(userID uuid.UUID) context.Context {
	return idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: userID}})
}

func TestFieldOperationsRejectOtherForms(t *testing.T) {
	e := newAccessEnv(t)
	victim, attacker := as(uuid.New()), as(uuid.New())

	vf, err := e.forms.CreateForm(victim, "victim", nil)
	require.NoError(t, err)
	vs, err := e.steps.CreateStep(victim, models.CreateFormStepInput{FormID: vf.ID, Title: "step", PositionHint: 1})
	require.NoError(t, err)
	input := models.CreateStepFieldInput{
		FormID: vf.ID, StepID: vs.ID, Key: "secret", Title: "Secret", PositionHint: 1, Type: models.FieldTypeSelect,
		SelectConfig: &models.CreateFieldSelectConfigInput{
			Behaviour: "dropdown-radio", ValueType: "string", Options: json.RawMessage(`[{"label":"A","value":"a"}]`),
		},
	}
	vfield, err := e.fields.Create(victim, input)
	require.NoError(t, err)

	af, err := e.forms.CreateForm(attacker, "attacker", nil)
	require.NoError(t, err)
	as1, err := e.steps.CreateStep(attacker, models.CreateFormStepInput{FormID: af.ID, Title: "step", PositionHint: 1})
	require.NoError(t, err)

	edit := []models.UpdateStepFieldInput{{
		StepID: vs.ID, ID: vfield.ID, Key: "hacked", Title: "Hacked", PositionHint: 1, Type: models.FieldTypeString,
	}}
	config := models.FieldSelectConfig{
		FieldID: vfield.ID, Behaviour: "dropdown-radio", ValueType: "string", Options: json.RawMessage(`[{"label":"X","value":"x"}]`),
	}

	_, err = e.fields.ListFields(attacker, af.ID, vs.ID)
	require.ErrorIs(t, err, errs.ErrStepNotFound)
	stolen := input
	stolen.FormID, stolen.Key = af.ID, "injected"
	_, err = e.fields.Create(attacker, stolen)
	require.ErrorIs(t, err, errs.ErrStepNotFound)
	require.ErrorIs(t, e.fields.BulkEdit(attacker, af.ID, vs.ID, edit), errs.ErrStepNotFound)

	// neither the victim's step nor one of the attacker's own reaches the field
	for _, stepID := range []uuid.UUID{vs.ID, as1.ID} {
		require.ErrorIs(t, e.fields.DeleteField(attacker, af.ID, stepID, vfield.ID), errs.ErrFieldNotFound)
		_, err = e.fields.GetSelectConfig(attacker, af.ID, stepID, vfield.ID)
		require.ErrorIs(t, err, errs.ErrFieldNotFound)
		_, err = e.fields.UpdateSelectConfig(attacker, af.ID, stepID, config)
		require.ErrorIs(t, err, errs.ErrFieldNotFound)
	}

	list, err := e.fields.ListFields(victim, vf.ID, vs.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "secret", list[0].Key)

	// the form's own owner keeps every operation
	_, err = e.fields.GetSelectConfig(victim, vf.ID, vs.ID, vfield.ID)
	require.NoError(t, err)
	_, err = e.fields.UpdateSelectConfig(victim, vf.ID, vs.ID, config)
	require.NoError(t, err)
	edit[0].Key, edit[0].Type = "renamed", models.FieldTypeSelect
	require.NoError(t, e.fields.BulkEdit(victim, vf.ID, vs.ID, edit))
	require.NoError(t, e.fields.DeleteField(victim, vf.ID, vs.ID, vfield.ID))
}

func TestFormMembers(t *testing.T) {
	e := newAccessEnv(t)
	ownerID, adminID, coOwnerID, memberID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	owner, admin := as(ownerID), as(adminID)

	f, err := e.forms.CreateForm(owner, "form", nil)
	require.NoError(t, err)
	add := func(ctx context.Context, userID uuid.UUID, role models.FormMemberRole) error {
		return e.forms.AddFormMember(ctx, models.AddFormMemberInput{FormID: f.ID, UserID: userID, Role: role})
	}
	remove := func(ctx context.Context, userID uuid.UUID) error {
		return e.forms.RemoveFormMember(ctx, models.RemoveFormMemberInput{FormID: f.ID, UserID: userID})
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
	_, err = e.formsRepo.GetMember(context.Background(), memberID, f.ID)
	require.ErrorIs(t, err, database.ErrNotFound)
	require.NoError(t, remove(owner, coOwnerID))
}

func TestNamespaceMembers(t *testing.T) {
	e := newAccessEnv(t)
	ownerID, adminID, coOwnerID, memberID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	owner, admin := as(ownerID), as(adminID)

	ns, err := e.ns.CreateNamespace(owner, "access-"+uuid.New().String())
	require.NoError(t, err)
	add := func(ctx context.Context, userID uuid.UUID, role models.NamespaceMemberRole) error {
		return e.ns.AddNamespaceMember(ctx, models.AddNamespaceMemberInput{NamespaceID: ns.ID, UserID: userID, Role: role})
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
	_, err = e.nsRepo.GetMember(context.Background(), ownerID, ns.ID)
	require.NoError(t, err)

	require.NoError(t, remove(admin, memberID))
	_, err = e.nsRepo.GetMember(context.Background(), memberID, ns.ID)
	require.ErrorIs(t, err, database.ErrNotFound)
	require.NoError(t, remove(owner, coOwnerID))
}
