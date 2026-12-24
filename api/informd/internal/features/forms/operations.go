package forms

import (
	"Informd/errs"
	"Informd/internal/authz"
	"Informd/internal/sqlc"
	"Informd/models"
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/validator"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	Tx    database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) AddFormMember(ctx context.Context, caller *idx.Identity, payload models.AddFormMemberInput) error {
	if caller.Sub.ID == payload.UserID {
		return errs.ErrAddSelfToForm
	}

	form, err := o.DB.GetFormByID(ctx, payload.FormID)
	if err != nil {
		return err
	}

	if payload.UserID == form.OwnerID {
		return errs.ErrFormOwnerAlreadyMember
	}
	minRole := models.FormMemberRoleAdmin
	if payload.Role == models.FormMemberRoleOwner {
		minRole = models.FormMemberRoleOwner
	}
	_, err = o.Authz.Form(ctx, form.ID, minRole)
	if err != nil {
		return err
	}

	_, err = o.DB.GetFormMember(ctx, sqlc.GetFormMemberParams{UserID: payload.UserID, FormID: form.ID})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err == nil {
		return errs.ErrAlreadyFormMember
	}

	return o.DB.AddFormMember(ctx, sqlc.AddFormMemberParams{
		UserID:  payload.UserID,
		FormID:  payload.FormID,
		Role:    payload.Role,
		AddedAt: time.Now(),
		AddedBy: caller.Sub.ID,
	})
}

func (o *Operations) ArchiveForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusClosed {
		return nil, errs.ErrArchiveNotClosed
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.DB.ArchiveForm(ctx, formID)
}

func (o *Operations) CloseForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusOpen {
		return nil, errs.ErrCloseNotOpen
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.DB.CloseForm(ctx, formID)
}

func (o *Operations) CreateForm(ctx context.Context, caller *idx.Identity, title string, namespaceID *uuid.UUID) (*models.Form, error) {
	if namespaceID != nil {
		return o.createNamespaceForm(ctx, title, *namespaceID)
	}

	form := &models.Form{OwnerID: caller.Sub.ID, CreatedBy: caller.Sub.ID, Title: title, Status: models.FormStatusDraft}
	err := validator.Validate(form)
	if err != nil {
		return nil, err
	}

	var created *models.Form
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.DB.CreateForm(ctx, sqlc.CreateFormParams{
			NamespaceID: form.NamespaceID,
			CreatedBy:   form.CreatedBy,
			OwnerID:     form.OwnerID,
			Name:        form.Title,
			Status:      form.Status,
		})
		if err != nil {
			return err
		}

		return o.DB.AddFormMember(ctx, sqlc.AddFormMemberParams{
			UserID:  caller.Sub.ID,
			FormID:  created.ID,
			Role:    models.FormMemberRoleOwner,
			AddedAt: time.Now(),
			AddedBy: caller.Sub.ID,
		})
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

// createNamespaceForm creates a draft form inside a namespace. The
// namespace's owner owns it, and its members reach it through their
// namespace role, so it gets no member rows.
func (o *Operations) createNamespaceForm(ctx context.Context, title string, namespaceID uuid.UUID) (*models.Form, error) {
	namespace, err := o.DB.GetNamespaceByID(ctx, namespaceID)
	if err != nil {
		return nil, err
	}

	ident, err := o.Authz.Namespace(ctx, namespace.ID, models.NamespaceMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	form := &models.Form{
		NamespaceID: &namespace.ID,
		OwnerID:     namespace.OwnerID,
		CreatedBy:   ident.Sub.ID,
		Title:       title,
		Status:      models.FormStatusDraft,
	}
	err = validator.Validate(form)
	if err != nil {
		return nil, err
	}

	return o.DB.CreateForm(ctx, sqlc.CreateFormParams{
		NamespaceID: form.NamespaceID,
		CreatedBy:   form.CreatedBy,
		OwnerID:     form.OwnerID,
		Name:        form.Title,
		Status:      form.Status,
	})
}

func (o *Operations) GetAnswerableForm(ctx context.Context, formID uuid.UUID) (*models.FormAnswerable, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusOpen {
		return nil, errs.ErrFormNotAnswerable
	}

	steps, err := o.DB.ListStepsByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}
	fields, err := o.DB.ListFieldsByFormID(ctx, formID)
	if err != nil {
		return nil, err
	}

	fieldsByStep := make(map[uuid.UUID][]models.FieldAnswerable)
	for _, f := range fields {
		var selectConfig *models.FieldSelectConfig
		if f.Type == models.FieldTypeSelect {
			selectConfig, err = o.DB.GetFieldSelectConfig(ctx, f.ID)
			if err != nil {
				return nil, err
			}
		}

		fieldsByStep[f.StepID] = append(fieldsByStep[f.StepID], models.FieldAnswerable{
			Field:             f,
			FieldSelectConfig: selectConfig,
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

func (o *Operations) ListMyForms(ctx context.Context, caller *idx.Identity, namespaceID *uuid.UUID) ([]models.Form, error) {
	if namespaceID != nil {
		_, err := o.Authz.Namespace(ctx, *namespaceID, models.NamespaceMemberRoleMember)
		if err != nil {
			return nil, err
		}
		return o.DB.ListNamespaceForms(ctx, namespaceID)
	}

	return o.DB.ListMyForms(ctx, caller.Sub.ID)
}

func (o *Operations) ListMyArchivedForms(ctx context.Context, caller *idx.Identity, namespaceID *uuid.UUID) ([]models.Form, error) {
	if namespaceID != nil {
		_, err := o.Authz.Namespace(ctx, *namespaceID, models.NamespaceMemberRoleMember)
		if err != nil {
			return nil, err
		}
		return o.DB.ListNamespaceArchivedForms(ctx, namespaceID)
	}

	return o.DB.ListMyArchivedForms(ctx, caller.Sub.ID)
}

func (o *Operations) OpenForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}

	if form.Status != models.FormStatusDraft {
		return nil, errs.ErrOpenNotDraft
	}

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.DB.OpenForm(ctx, formID)
}

func (o *Operations) RedraftForm(ctx context.Context, formID uuid.UUID) (*models.Form, error) {
	form, err := o.DB.GetFormByID(ctx, formID)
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

	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.DB.DraftForm(ctx, formID)
}

func (o *Operations) RemoveFormMember(ctx context.Context, caller *idx.Identity, payload models.RemoveFormMemberInput) error {
	if caller.Sub.ID == payload.UserID {
		return errs.ErrRemoveSelfFromForm
	}

	form, err := o.DB.GetFormByID(ctx, payload.FormID)
	if err != nil {
		return err
	}

	if payload.UserID == form.OwnerID {
		return errs.ErrRemoveFormOwner
	}
	_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleAdmin)
	if err != nil {
		return err
	}

	member, err := o.DB.GetFormMember(ctx, sqlc.GetFormMemberParams{UserID: payload.UserID, FormID: form.ID})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err != nil {
		return errs.ErrNotFormMember
	}

	if member.Role == models.FormMemberRoleOwner {
		_, err = o.Authz.Form(ctx, form.ID, models.FormMemberRoleOwner)
		if err != nil {
			return err
		}
	}

	return o.DB.RemoveFormMember(ctx, sqlc.RemoveFormMemberParams{UserID: payload.UserID, FormID: payload.FormID})
}
