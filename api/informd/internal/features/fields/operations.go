package fields

import (
	"Informd/errs"
	"Informd/internal/authz"
	"Informd/internal/sqlc"
	"Informd/models"
	"context"
	"encoding/json"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/validator"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	Tx    database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// Every operation checks the caller's role on the form, then that the step
// or field belongs to that form: IDs of other forms are public, and the role
// says nothing about them.

func (o *Operations) BulkEditFields(ctx context.Context, formID, stepID uuid.UUID, body []models.UpdateFieldRequest) error {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}
	_, err = o.DB.GetStepInForm(ctx, sqlc.GetStepInFormParams{ID: stepID, FormID: formID})
	if err != nil {
		return err
	}
	return o.DB.BulkEditFields(ctx, xslices.MapSlice(body, func(f models.UpdateFieldRequest) sqlc.BulkEditFieldsParams {
		return sqlc.BulkEditFieldsParams{
			Key:          f.Key,
			Title:        f.Title,
			Description:  f.Description,
			PositionHint: f.PositionHint,
			Required:     f.Required,
			Type:         f.Type,
			Placeholder:  rawJSON(f.Placeholder),
			DefaultValue: rawJSON(f.DefaultValue),
			Config:       rawJSON(f.Config),
			ID:           f.ID,
			StepID:       stepID,
		}
	}))
}

// rawJSON is a decoded JSON object, encoded again. It can't fail.
func rawJSON(v *map[string]any) *json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return new(json.RawMessage(b))
}

func (o *Operations) CreateField(ctx context.Context, req models.CreateFieldInput) (*models.Field, error) {
	_, err := o.Authz.Form(ctx, req.FormID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	field := &models.Field{
		StepID:       req.StepID,
		Key:          req.Key,
		Title:        req.Title,
		Description:  req.Description,
		PositionHint: req.PositionHint,
		Required:     req.Required,
		Type:         req.Type,
		Placeholder:  rawJSON(req.Placeholder),
		DefaultValue: rawJSON(req.DefaultValue),
		Config:       rawJSON(req.Config),
	}
	err = validator.Validate(field)
	if err != nil {
		return nil, err
	}

	_, err = o.DB.GetStepInForm(ctx, sqlc.GetStepInFormParams{ID: req.StepID, FormID: req.FormID})
	if err != nil {
		return nil, err
	}

	var created *models.Field
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.DB.CreateField(ctx, sqlc.CreateFieldParams{
			StepID:       field.StepID,
			Key:          field.Key,
			Title:        field.Title,
			Description:  field.Description,
			PositionHint: field.PositionHint,
			Required:     field.Required,
			Type:         field.Type,
			Placeholder:  field.Placeholder,
			DefaultValue: field.DefaultValue,
			Config:       field.Config,
		})
		if err != nil || req.Type != models.FieldTypeSelect || req.SelectConfig == nil {
			return err
		}
		options, _ := json.Marshal(req.SelectConfig.Options) // it came as JSON, so it can't fail
		_, err = o.DB.CreateFieldSelectConfig(ctx, sqlc.CreateFieldSelectConfigParams{
			FieldID:   created.ID,
			Behaviour: req.SelectConfig.Behaviour,
			ValueType: req.SelectConfig.ValueType,
			Options:   options,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (o *Operations) DeleteField(ctx context.Context, formID, stepID, fieldID uuid.UUID) error {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}

	_, err = o.DB.GetFieldInStep(ctx, sqlc.GetFieldInStepParams{ID: fieldID, StepID: stepID, FormID: formID})
	if err != nil {
		return err
	}

	return o.DB.DeleteField(ctx, fieldID)
}

func (o *Operations) EditSelectConfig(ctx context.Context, formID, stepID uuid.UUID, req models.EditSelectConfigInput) (*models.FieldSelectConfig, error) {
	options, err := json.Marshal(req.Options)
	if err != nil {
		return nil, errs.ErrInvalidSelectOptions
	}
	_, err = o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	_, err = o.DB.GetFieldInStep(ctx, sqlc.GetFieldInStepParams{ID: req.FieldID, StepID: stepID, FormID: formID})
	if err != nil {
		return nil, err
	}
	return o.DB.UpdateFieldSelectConfig(ctx, sqlc.UpdateFieldSelectConfigParams{
		FieldID:   req.FieldID,
		Behaviour: req.Behaviour,
		ValueType: req.ValueType,
		Options:   options,
	})
}

func (o *Operations) GetSelectConfig(ctx context.Context, formID, stepID, fieldID uuid.UUID) (*models.FieldSelectConfig, error) {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	_, err = o.DB.GetFieldInStep(ctx, sqlc.GetFieldInStepParams{ID: fieldID, StepID: stepID, FormID: formID})
	if err != nil {
		return nil, err
	}

	return o.DB.GetFieldSelectConfig(ctx, fieldID)
}

func (o *Operations) ListFields(ctx context.Context, formID, stepID uuid.UUID) ([]models.Field, error) {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	_, err = o.DB.GetStepInForm(ctx, sqlc.GetStepInFormParams{ID: stepID, FormID: formID})
	if err != nil {
		return nil, err
	}

	return o.DB.ListFieldsByStepID(ctx, stepID)
}
