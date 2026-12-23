// Package fields is the fields feature: its repo, handlers and operations.
// Build wires it.
package fields

import (
	"Informd/errs"
	"Informd/internal/authz"
	"Informd/models"
	"Informd/ports"
	"context"
	"encoding/json"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/validator"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	Forms      ports.FormsRepo
	Steps      ports.StepRepo
	Fields     ports.FieldsRepo
	Namespaces ports.NamespaceRepo
	Authz      *authz.Service
	// Tx opens the transactions multi-step writes run in; threaded from
	// boot, no package-level runner.
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// Every operation checks the caller's role on the form, then that the step
// or field belongs to that form: IDs of other forms are public, and the role
// says nothing about them.

func (o *Operations) BulkEdit(ctx context.Context, formID, stepID uuid.UUID, payload []models.UpdateStepFieldInput) error {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}

	_, err = o.Steps.GetInForm(ctx, formID, stepID)
	if err != nil {
		return err
	}

	fields := xslices.MapSlice(payload, models.UpdateStepFieldInputToField)
	return o.Fields.BulkEdit(ctx, fields)
}

// BulkEditFields encodes each entry's JSON values, then edits the step's
// fields through BulkEdit.
func (o *Operations) BulkEditFields(ctx context.Context, formID, stepID uuid.UUID, body []models.UpdateFieldRequest) error {
	payload := make([]models.UpdateStepFieldInput, 0, len(body))
	for _, f := range body {
		payload = append(payload, models.UpdateStepFieldInput{
			StepID:       stepID,
			ID:           f.ID,
			Key:          f.Key,
			Title:        f.Title,
			Description:  f.Description,
			PositionHint: f.PositionHint,
			Required:     f.Required,
			Type:         f.Type,
			Placeholder:  mustMarshal(f.Placeholder),
			DefaultValue: mustMarshal(f.DefaultValue),
			Config:       mustMarshal(f.Config),
			SelectConfig: mapSelectConfig(f.SelectConfig),
		})
	}
	return o.BulkEdit(ctx, formID, stepID, payload)
}

// CreateField encodes the request's JSON values, then creates the field
// through Create.
func (o *Operations) CreateField(ctx context.Context, req models.CreateFieldInput) (*models.Field, error) {
	return o.Create(ctx, models.CreateStepFieldInput{
		FormID:       req.FormID,
		StepID:       req.StepID,
		Key:          req.Key,
		Title:        req.Title,
		Description:  req.Description,
		PositionHint: req.PositionHint,
		Required:     req.Required,
		Type:         req.Type,
		Placeholder:  mustMarshal(req.Placeholder),
		DefaultValue: mustMarshal(req.DefaultValue),
		Config:       mustMarshal(req.Config),
		SelectConfig: mapSelectConfig(req.SelectConfig),
	})
}

func mustMarshal(v *map[string]any) *json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	raw := new(json.RawMessage(b))
	return raw
}

func mapSelectConfig(sc *models.CreateFieldSelectConfigRequest) *models.CreateFieldSelectConfigInput {
	if sc == nil {
		return nil
	}
	options, _ := json.Marshal(sc.Options)
	return &models.CreateFieldSelectConfigInput{
		Behaviour: sc.Behaviour,
		ValueType: sc.ValueType,
		Options:   options,
	}
}

func (o *Operations) Create(ctx context.Context, payload models.CreateStepFieldInput) (*models.Field, error) {
	_, err := o.Authz.Form(ctx, payload.FormID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	field := &models.Field{
		StepID:       payload.StepID,
		Key:          payload.Key,
		Title:        payload.Title,
		Description:  payload.Description,
		PositionHint: payload.PositionHint,
		Required:     payload.Required,
		Type:         payload.Type,
		Placeholder:  payload.Placeholder,
		DefaultValue: payload.DefaultValue,
		Config:       payload.Config,
	}
	err = validator.Validate(field)
	if err != nil {
		return nil, err
	}

	_, err = o.Steps.GetInForm(ctx, payload.FormID, payload.StepID)
	if err != nil {
		return nil, err
	}

	var created *models.Field
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.Fields.Create(ctx, *field)
		if err != nil {
			return err
		}
		if payload.Type == models.FieldTypeSelect && payload.SelectConfig != nil {
			_, err = o.Fields.CreateSelectConfig(ctx, models.FieldSelectConfig{
				FieldID:   created.ID,
				Behaviour: payload.SelectConfig.Behaviour,
				ValueType: payload.SelectConfig.ValueType,
				Options:   payload.SelectConfig.Options,
			})
			if err != nil {
				return err
			}
		}
		return nil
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

	_, err = o.Fields.GetInStep(ctx, formID, stepID, fieldID)
	if err != nil {
		return err
	}

	return o.Fields.Delete(ctx, fieldID)
}

// EditSelectConfig encodes the request's options, then replaces the field's
// select configuration through UpdateSelectConfig.
func (o *Operations) EditSelectConfig(ctx context.Context, formID, stepID uuid.UUID, req models.EditSelectConfigInput) (*models.FieldSelectConfig, error) {
	options, err := json.Marshal(req.Options)
	if err != nil {
		return nil, errs.ErrInvalidSelectOptions
	}
	return o.UpdateSelectConfig(ctx, formID, stepID, models.FieldSelectConfig{
		FieldID:   req.FieldID,
		Behaviour: req.Behaviour,
		ValueType: req.ValueType,
		Options:   options,
	})
}

func (o *Operations) UpdateSelectConfig(ctx context.Context, formID, stepID uuid.UUID, payload models.FieldSelectConfig) (*models.FieldSelectConfig, error) {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	_, err = o.Fields.GetInStep(ctx, formID, stepID, payload.FieldID)
	if err != nil {
		return nil, err
	}

	return o.Fields.UpdateSelectConfig(ctx, payload)
}

func (o *Operations) GetSelectConfig(ctx context.Context, formID, stepID, fieldID uuid.UUID) (*models.FieldSelectConfig, error) {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	_, err = o.Fields.GetInStep(ctx, formID, stepID, fieldID)
	if err != nil {
		return nil, err
	}

	return o.Fields.GetSelectConfig(ctx, fieldID)
}

func (o *Operations) ListFields(ctx context.Context, formID, stepID uuid.UUID) ([]models.Field, error) {
	_, err := o.Authz.Form(ctx, formID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	_, err = o.Steps.GetInForm(ctx, formID, stepID)
	if err != nil {
		return nil, err
	}

	return o.Fields.ListByStepID(ctx, stepID)
}
