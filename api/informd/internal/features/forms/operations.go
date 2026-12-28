package forms

import (
	"context"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) AddFormMember(ctx context.Context, caller *idx.Identity, payload models.AddFormMemberInput) error {
	form, err := o.DB.GetFormByID(ctx, payload.FormID)
	if err != nil {
		return err
	}

	minRole := models.FormMemberRoleAdmin
	if payload.Role == models.FormMemberRoleOwner {
		minRole = models.FormMemberRoleOwner
	}
	_, err = o.Authz.Form(ctx, form.ID, minRole)
	if err != nil {
		return err
	}
	if caller.Sub.ID == payload.UserID {
		return errs.ErrAddSelfToForm
	}
	if form.OwnerID != nil && payload.UserID == *form.OwnerID {
		return errs.ErrFormOwnerAlreadyMember
	}

	member, err := o.DB.GetFormMember(ctx, db.GetFormMemberParams{UserID: payload.UserID, FormID: form.ID})
	if err != nil {
		return err
	}
	if member != nil {
		return errs.ErrAlreadyFormMember
	}

	event := audit_log.Event{Action: models.AuditFormMemberAdded, FormID: &form.ID, Target: &payload.UserID, After: audit_log.Fields{"role": payload.Role}}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.AddFormMember(ctx, db.AddFormMemberParams{
			UserID:  payload.UserID,
			FormID:  payload.FormID,
			Role:    payload.Role,
			AddedAt: time.Now(),
			AddedBy: caller.Sub.ID,
		})
	})
}

func (o *Operations) ArchiveForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusClosed {
		return nil, errs.ErrArchiveNotClosed
	}

	return o.changeStatus(ctx, formID, models.AuditFormArchived, o.DB.ArchiveForm)
}

// changeStatus makes a change of status and records it.
func (o *Operations) changeStatus(ctx context.Context, formID uuid.UUID, action models.AuditAction, change func(context.Context, uuid.UUID) (*models.Form, error)) (form *models.Form, err error) {
	event := audit_log.Event{Action: action, FormID: &formID, Target: &formID}
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		form, err = change(ctx, formID)
		return err
	})
	return form, err
}

func (o *Operations) CloseForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusOpen {
		return nil, errs.ErrCloseNotOpen
	}

	return o.changeStatus(ctx, formID, models.AuditFormClosed, o.DB.CloseForm)
}

func (o *Operations) CreateForm(ctx context.Context, caller *idx.Identity, body models.CreateFormInput) (*models.Form, error) {
	form := db.CreateFormParams{CreatedBy: caller.Sub.ID, NamespaceID: body.NamespaceID, GroupID: body.GroupID, Name: body.Title, Status: models.FormStatusDraft}
	if body.GroupID != nil {
		group, err := o.DB.GetGroupByID(ctx, *body.GroupID)
		if err != nil {
			return nil, err
		}
		if body.NamespaceID != nil && *body.NamespaceID != group.NamespaceID {
			return nil, errs.ErrGroupOfAnotherNamespace
		}
		form.NamespaceID = &group.NamespaceID
	}
	if form.NamespaceID == nil {
		form.OwnerID = &caller.Sub.ID
	} else {
		_, err := o.Authz.Namespace(ctx, *form.NamespaceID, models.NamespaceMemberRoleAdmin)
		if err != nil {
			return nil, err
		}
	}

	event := audit_log.Event{Action: models.AuditFormCreated, NamespaceID: form.NamespaceID, GroupID: form.GroupID, After: audit_log.Fields{"name": body.Title}}
	var created *models.Form
	err := o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) (err error) {
		created, err = o.DB.CreateForm(ctx, form)
		if err != nil {
			return err
		}
		event.FormID, event.Target = &created.ID, &created.ID
		if form.NamespaceID != nil {
			return nil // its members reach the form through their namespace role
		}
		return o.DB.AddFormMember(ctx, db.AddFormMemberParams{
			UserID:  caller.Sub.ID,
			FormID:  created.ID,
			Role:    models.FormMemberRoleOwner,
			AddedAt: time.Now(),
			AddedBy: caller.Sub.ID,
		})
	})
	return created, err
}

func (o *Operations) GetAnswerableForm(ctx context.Context, formID uuid.UUID) (*models.FormAnswerable, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusOpen {
		return nil, errs.ErrFormNotOpen
	}

	steps, err := o.DB.ListStepsByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}
	fields, err := o.DB.ListFieldsByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}

	configs, err := o.DB.ListSelectConfigsByForm(ctx, formID)
	if err != nil {
		return nil, err
	}
	configByField := make(map[uuid.UUID]*models.FieldSelectConfig, len(configs))
	for i := range configs {
		configByField[configs[i].FieldID] = &configs[i]
	}

	fieldsByStep := make(map[uuid.UUID][]models.FieldAnswerable)
	for _, f := range fields {
		fieldsByStep[f.StepID] = append(fieldsByStep[f.StepID], models.FieldAnswerable{
			Field:             f,
			FieldSelectConfig: configByField[f.ID],
		})
	}

	fullSteps := make([]models.StepAnswerable, len(steps))
	for i, s := range steps {
		fullSteps[i] = models.StepAnswerable{
			Step:   s,
			Fields: fieldsByStep[s.ID],
		}
	}

	return &models.FormAnswerable{
		Form:  *form,
		Steps: fullSteps,
	}, nil
}

func (o *Operations) GetFullForm(ctx context.Context, formID uuid.UUID) (*models.FullForm, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	steps, err := o.DB.ListStepsByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}
	fields, err := o.DB.ListFieldsByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}
	answers, err := o.DB.GetAnswersByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}
	responses, err := o.DB.ListResponsesByForm(ctx, formID)
	if err != nil {
		return nil, err
	}
	responders, err := o.DB.GetRespondersByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}

	responderByID := make(map[uuid.UUID]models.Responder, len(responders))
	for _, r := range responders {
		responderByID[r.ID] = r
	}

	responseByID := make(map[uuid.UUID]models.Response, len(responses))
	for _, r := range responses {
		responseByID[r.ID] = r
	}

	answersByField := make(map[uuid.UUID][]models.FullAnswer)
	for _, a := range answers {
		email := "anonymous"
		if response, ok := responseByID[a.ResponseID]; ok {
			if response.ResponderID != nil {
				if r, ok := responderByID[*response.ResponderID]; ok {
					email = r.Email
				}
			} else if response.Email != nil {
				email = *response.Email
			}
		}
		if a.FieldID != nil {
			answersByField[*a.FieldID] = append(answersByField[*a.FieldID], models.FullAnswer{
				Answer:    a,
				Responder: email,
			})
		}
	}

	fieldsByStep := make(map[uuid.UUID][]models.FullField)
	for _, f := range fields {
		fieldsByStep[f.StepID] = append(fieldsByStep[f.StepID], models.FullField{
			Field:   f,
			Answers: answersByField[f.ID],
		})
	}

	fullSteps := make([]models.FullStep, len(steps))
	for i, s := range steps {
		fullSteps[i] = models.FullStep{
			Step:   s,
			Fields: fieldsByStep[s.ID],
		}
	}

	return &models.FullForm{
		Form:  *form,
		Steps: fullSteps,
	}, nil
}

func (o *Operations) GetFormResponseCount(ctx context.Context, formID uuid.UUID) (int, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return 0, err
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleMember)
	if err != nil {
		return 0, err
	}

	n, err := o.DB.CountFormResponses(ctx, formID)
	return int(n), err
}

func (o *Operations) ListFormMembers(ctx context.Context, formID uuid.UUID) ([]models.FormMember, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleMember)
	if err != nil {
		return nil, err
	}

	return o.DB.ListDirectFormMembers(ctx, form.ID)
}

func (o *Operations) ListMyForms(ctx context.Context, caller *idx.Identity, f models.FormFilter) ([]models.Form, error) {
	return o.list(ctx, caller, f, false)
}

func (o *Operations) ListMyArchivedForms(ctx context.Context, caller *idx.Identity, f models.FormFilter) ([]models.Form, error) {
	return o.list(ctx, caller, f, true)
}

func (o *Operations) list(ctx context.Context, caller *idx.Identity, f models.FormFilter, archived bool) ([]models.Form, error) {
	forms := db.ListFormsParams{Archived: archived}
	switch {
	case f.GroupID != nil:
		group, err := o.DB.GetGroupByID(ctx, *f.GroupID)
		if err != nil {
			return nil, err
		}
		_, err = o.Authz.Namespace(ctx, group.NamespaceID, models.NamespaceMemberRoleMember)
		if err != nil {
			return nil, err
		}
		forms.GroupID = f.GroupID
	case f.NamespaceID != nil:
		_, err := o.Authz.Namespace(ctx, *f.NamespaceID, models.NamespaceMemberRoleMember)
		if err != nil {
			return nil, err
		}
		forms.NamespaceID = f.NamespaceID
	default:
		forms.OwnerID = &caller.Sub.ID
	}
	return o.DB.ListForms(ctx, forms)
}

func (o *Operations) OpenForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusDraft {
		return nil, errs.ErrOpenNotDraft
	}

	return o.changeStatus(ctx, formID, models.AuditFormOpened, o.DB.OpenForm)
}

func (o *Operations) RedraftForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusOpen {
		return nil, errs.ErrRedraftNotOpen
	}

	count, err := o.DB.CountFormResponses(ctx, formID)
	if err != nil {
		return nil, err
	}

	if count != 0 {
		return nil, errs.ErrRedraftWithResponses
	}

	return o.changeStatus(ctx, formID, models.AuditFormRedrafted, o.DB.DraftForm)
}

func (o *Operations) RemoveFormMember(ctx context.Context, caller *idx.Identity, payload models.RemoveFormMemberInput) error {
	form, err := o.DB.GetFormByID(ctx, payload.FormID)
	if err != nil {
		return err
	}
	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}
	if caller.Sub.ID == payload.UserID {
		return errs.ErrRemoveSelfFromForm
	}
	if form.OwnerID != nil && payload.UserID == *form.OwnerID {
		return errs.ErrRemoveFormOwner
	}

	member, err := o.DB.GetFormMember(ctx, db.GetFormMemberParams{UserID: payload.UserID, FormID: form.ID})
	if err != nil {
		return err
	}
	if member == nil {
		return errs.ErrNotFormMember
	}

	if member.Role == models.FormMemberRoleOwner {
		_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleOwner)
		if err != nil {
			return err
		}
	}

	event := audit_log.Event{Action: models.AuditFormMemberRemoved, FormID: &form.ID, Target: &payload.UserID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.RemoveFormMember(ctx, db.RemoveFormMemberParams{UserID: payload.UserID, FormID: payload.FormID})
	})
}
