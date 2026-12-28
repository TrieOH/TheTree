package fields

import (
	"context"
	"encoding/json"
	"slices"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"

	"github.com/TrieOH/ts/kit/validator"
	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// edited records an edit of a form's questions, whether it went through or not.
func (o *Operations) edited(ctx context.Context, formID uuid.UUID, err error) {
	event := audit_log.Event{Action: models.AuditFormEdited, FormID: &formID, Target: &formID}
	if err != nil {
		o.Audit.FailedIf(ctx, err, event)
		return
	}
	o.Audit.Observe(ctx, event)
}

// Every operation checks the caller's role on the form, then that the step
// or field belongs to that form: IDs of other forms are public, and the role
// says nothing about them.

func (o *Operations) BulkEditFields(ctx context.Context, formID, stepID uuid.UUID, body []models.UpdateFieldRequest) (err error) {
	_, err = o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}
	defer func() { o.edited(ctx, formID, err) }()

	_, err = o.DB.GetStepInForm(ctx, db.GetStepInFormParams{ID: stepID, FormID: formID})
	if err != nil {
		return err
	}
	for _, f := range body {
		if f.Type == models.FieldTypeSelect && f.SelectConfig != nil && len(f.SelectConfig.Options) == 0 {
			return errs.ErrSelectWithoutOptions
		}
	}
	return o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.BulkEditFields(ctx, xslices.MapSlice(body, func(f models.UpdateFieldRequest) db.BulkEditFieldsParams {
			return db.BulkEditFieldsParams{
				Key:          f.Key,
				Title:        f.Title,
				Description:  f.Description,
				PositionHint: int(f.PositionHint),
				Required:     f.Required,
				Type:         f.Type,
				Placeholder:  rawJSON(f.Placeholder),
				DefaultValue: rawJSON(f.DefaultValue),
				Config:       rawJSON(f.Config),
				ID:           f.ID,
				StepID:       stepID,
			}
		}))
		if err != nil {
			return err
		}
		for _, f := range body {
			if f.Type != models.FieldTypeSelect || f.SelectConfig == nil {
				continue
			}
			options, _ := json.Marshal(f.SelectConfig.Options) // it came as JSON, so it can't fail
			err = o.DB.UpsertFieldSelectConfig(ctx, db.UpsertFieldSelectConfigParams{
				FieldID: f.ID, StepID: stepID, Behaviour: f.SelectConfig.Behaviour, ValueType: f.SelectConfig.ValueType, Options: options,
			})
			if err != nil {
				return err
			}
		}
		// A field that became a select without options would break the form.
		configs, err := o.DB.ListSelectConfigsByForm(ctx, formID)
		if err != nil {
			return err
		}
		for _, f := range body {
			if f.Type == models.FieldTypeSelect && !slices.ContainsFunc(configs, func(c models.FieldSelectConfig) bool { return c.FieldID == f.ID }) {
				return errs.ErrSelectWithoutOptions
			}
		}
		return nil
	})
}

// rawJSON is a decoded JSON object, encoded again. It can't fail.
func rawJSON(v *map[string]any) *json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return new(json.RawMessage(b))
}

func (o *Operations) CreateField(ctx context.Context, req models.CreateFieldInput) (_ *models.Field, err error) {
	_, err = o.Authz.Form(ctx, req.FormID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	defer func() { o.edited(ctx, req.FormID, err) }()

	if req.Type == models.FieldTypeSelect && (req.SelectConfig == nil || len(req.SelectConfig.Options) == 0) {
		return nil, errs.ErrSelectWithoutOptions
	}

	field := &models.Field{
		StepID:       req.StepID,
		Key:          req.Key,
		Title:        req.Title,
		Description:  req.Description,
		PositionHint: int(req.PositionHint),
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

	_, err = o.DB.GetStepInForm(ctx, db.GetStepInFormParams{ID: req.StepID, FormID: req.FormID})
	if err != nil {
		return nil, err
	}

	return o.DB.InTx(ctx, func(ctx context.Context) (*models.Field, error) {
		created, err := o.DB.CreateField(ctx, db.CreateFieldParams{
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
		if err != nil || req.Type != models.FieldTypeSelect {
			return created, err
		}
		options, _ := json.Marshal(req.SelectConfig.Options) // it came as JSON, so it can't fail
		_, err = o.DB.CreateFieldSelectConfig(ctx, db.CreateFieldSelectConfigParams{
			FieldID:   created.ID,
			Behaviour: req.SelectConfig.Behaviour,
			ValueType: req.SelectConfig.ValueType,
			Options:   options,
		})
		return created, err
	})
}

func (o *Operations) DeleteField(ctx context.Context, formID, stepID, fieldID uuid.UUID) (err error) {
	_, err = o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}
	defer func() { o.edited(ctx, formID, err) }()

	_, err = o.DB.GetFieldInStep(ctx, db.GetFieldInStepParams{ID: fieldID, StepID: stepID, FormID: formID})
	if err != nil {
		return err
	}

	return o.DB.DeleteField(ctx, fieldID)
}

func (o *Operations) EditSelectConfig(ctx context.Context, formID, stepID uuid.UUID, req models.EditSelectConfigInput) (_ *models.FieldSelectConfig, err error) {
	if len(req.Options) == 0 {
		return nil, errs.ErrSelectWithoutOptions
	}
	_, err = o.Authz.Form(ctx, formID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	defer func() { o.edited(ctx, formID, err) }()

	_, err = o.DB.GetFieldInStep(ctx, db.GetFieldInStepParams{ID: req.FieldID, StepID: stepID, FormID: formID})
	if err != nil {
		return nil, err
	}
	options, _ := json.Marshal(req.Options) // it came as JSON, so it can't fail
	return o.DB.UpdateFieldSelectConfig(ctx, db.UpdateFieldSelectConfigParams{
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

	_, err = o.DB.GetFieldInStep(ctx, db.GetFieldInStepParams{ID: fieldID, StepID: stepID, FormID: formID})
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

	_, err = o.DB.GetStepInForm(ctx, db.GetStepInFormParams{ID: stepID, FormID: formID})
	if err != nil {
		return nil, err
	}

	return o.DB.ListFieldsByStepID(ctx, stepID)
}
