package authz_test

import (
	"testing"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/fields"
	"Informd/internal/features/forms"
	"Informd/internal/features/steps"
	"Informd/internal/testsetup"
	"Informd/models"

	"github.com/stretchr/testify/require"
)

type accessEnv struct {
	db     *db.DB
	forms  *forms.Operations
	steps  *steps.Operations
	fields *fields.Operations
}

func newAccessEnv(t *testing.T) accessEnv {
	t.Helper()
	w := testsetup.New(t)
	return accessEnv{
		db:     w.DB,
		forms:  forms.New(forms.Deps{DB: w.DB, Authz: w.Authz}),
		steps:  steps.New(steps.Deps{DB: w.DB, Authz: w.Authz}),
		fields: fields.New(fields.Deps{DB: w.DB, Authz: w.Authz}),
	}
}

func TestFieldOperationsRejectOtherForms(t *testing.T) {
	e := newAccessEnv(t)
	victim, attacker := testsetup.As(uuid.New()), testsetup.As(uuid.New())

	vf, err := e.forms.CreateForm(victim, testsetup.Caller(victim), models.CreateFormInput{Title: "victim"})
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

	af, err := e.forms.CreateForm(attacker, testsetup.Caller(attacker), models.CreateFormInput{Title: "attacker"})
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
