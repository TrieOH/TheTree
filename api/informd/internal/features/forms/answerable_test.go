package forms_test

import (
	"sync"
	"testing"
	"uuid"

	"Informd/gen/errs"
	"Informd/internal/features/fields"
	"Informd/internal/features/forms"
	"Informd/internal/features/responses"
	"Informd/internal/features/steps"
	"Informd/internal/testsetup"
	"Informd/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/types"
	"github.com/stretchr/testify/require"
)

func TestSelectNeedsItsOptions(t *testing.T) {
	w := testsetup.New(t)
	owner := testsetup.As(uuid.New())
	formOps := forms.New(forms.Deps{DB: w.DB, Authz: w.Authz})
	fieldOps := fields.New(fields.Deps{DB: w.DB, Authz: w.Authz})

	form, err := formOps.CreateForm(owner, testsetup.Caller(owner), models.CreateFormInput{Title: "Feedback"})
	require.NoError(t, err)
	step, err := steps.New(steps.Deps{DB: w.DB, Authz: w.Authz}).CreateStep(owner, models.CreateFormStepInput{FormID: form.ID, Title: "One", PositionHint: 1})
	require.NoError(t, err)

	field := models.CreateFieldInput{FormID: form.ID, StepID: step.ID, Key: "color", Title: "Color", PositionHint: 1, Type: models.FieldTypeSelect}
	_, err = fieldOps.CreateField(owner, field)
	require.ErrorIs(t, err, errs.ErrSelectWithoutOptions)

	field.Type = models.FieldTypeString
	created, err := fieldOps.CreateField(owner, field)
	require.NoError(t, err)
	edit := models.UpdateFieldRequest{ID: created.ID, Key: "color", Title: "Color", PositionHint: 1, Type: models.FieldTypeSelect}
	require.ErrorIs(t, fieldOps.BulkEditFields(owner, form.ID, step.ID, []models.UpdateFieldRequest{edit}), errs.ErrSelectWithoutOptions)

	edit.SelectConfig = &models.CreateFieldSelectConfigRequest{Behaviour: "radio", ValueType: "string", Options: []map[string]any{{"label": "Red", "value": "red"}}}
	require.NoError(t, fieldOps.BulkEditFields(owner, form.ID, step.ID, []models.UpdateFieldRequest{edit}))

	_, err = formOps.OpenForm(owner, form.ID)
	require.NoError(t, err)
	shown, err := formOps.GetAnswerableForm(t.Context(), form.ID)
	require.NoError(t, err)
	require.NotNil(t, shown.Steps[0].Fields[0].FieldSelectConfig)
}

func TestStrangersDontLearnTheStatus(t *testing.T) {
	w := testsetup.New(t)
	owner, stranger := testsetup.As(uuid.New()), testsetup.As(uuid.New())
	ops := forms.New(forms.Deps{DB: w.DB, Authz: w.Authz})
	form, err := ops.CreateForm(owner, testsetup.Caller(owner), models.CreateFormInput{Title: "Feedback"})
	require.NoError(t, err)

	_, err = ops.CloseForm(stranger, form.ID)
	require.ErrorIs(t, err, libauthz.ErrInsufficientRole)
	_, err = ops.CloseForm(owner, form.ID)
	require.ErrorIs(t, err, errs.ErrCloseNotOpen)
}

func TestSameNewEmailAtOnce(t *testing.T) {
	w := testsetup.New(t)
	owner := testsetup.As(uuid.New())
	formOps := forms.New(forms.Deps{DB: w.DB, Authz: w.Authz})
	form, err := formOps.CreateForm(owner, testsetup.Caller(owner), models.CreateFormInput{Title: "Feedback"})
	require.NoError(t, err)
	_, err = formOps.OpenForm(owner, form.ID)
	require.NoError(t, err)

	ops := responses.New(responses.Deps{DB: w.DB})
	failed := make([]error, 8)
	var wg sync.WaitGroup
	for i := range failed {
		wg.Go(func() {
			failed[i] = ops.SubmitResponse(t.Context(), models.SubmitResponseInput{
				FormID: form.ID, Email: new(types.Email("ana@example.com")), Answers: &[]models.SubmitAnswer{},
			})
		})
	}
	wg.Wait()
	for _, err := range failed {
		require.NoError(t, err)
	}
	count, err := formOps.GetFormResponseCount(owner, form.ID)
	require.NoError(t, err)
	require.Equal(t, len(failed), count)
}
