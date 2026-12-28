package emails

import (
	"context"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/rules/authz"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/email"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
	// Email sends what the jobs render.
	Email email.Sender
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// authorize lets a project's admins at the template of one kind.
func (o *Operations) authorize(ctx context.Context, projectID uuid.UUID, kind models.EmailTemplateKind) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	if !kind.Valid() {
		return errs.ErrInvalidTemplateKind
	}
	return nil
}

// effective is what a kind's emails use: the project's override, or the
// built-in default when it's nil.
func effective(kind models.EmailTemplateKind, override *models.EmailTemplate) models.EffectiveEmailTemplate {
	if override != nil {
		return models.EffectiveEmailTemplate{Kind: kind, Subject: override.Subject, Body: override.Body, Source: SourceOverride}
	}
	def := Default(kind)
	return models.EffectiveEmailTemplate{Kind: kind, Subject: def.Subject, Body: def.Body, Source: SourceDefault}
}

// GetEmailTemplate returns the effective template for a kind.
func (o *Operations) GetEmailTemplate(ctx context.Context, projectID uuid.UUID, kind models.EmailTemplateKind) (*models.EffectiveEmailTemplate, error) {
	err := o.authorize(ctx, projectID, kind)
	if err != nil {
		return nil, err
	}
	override, err := o.DB.GetEmailTemplateByProjectAndKind(ctx, db.GetEmailTemplateByProjectAndKindParams{ProjectID: projectID, Kind: kind})
	if err != nil {
		return nil, err
	}
	return new(effective(kind, override)), nil
}

// ListEmailTemplates returns the effective templates for all kinds, each
// tagged with its source.
func (o *Operations) ListEmailTemplates(ctx context.Context, projectID uuid.UUID) ([]models.EffectiveEmailTemplate, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	overrides, err := o.DB.ListEmailTemplatesByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	byKind := make(map[models.EmailTemplateKind]*models.EmailTemplate, len(overrides))
	for i := range overrides {
		byKind[overrides[i].Kind] = &overrides[i]
	}

	out := make([]models.EffectiveEmailTemplate, 0, len(models.AllEmailTemplateKinds))
	for _, kind := range models.AllEmailTemplateKinds {
		out = append(out, effective(kind, byKind[kind]))
	}
	return out, nil
}

// PutEmailTemplate saves a project's override for a kind after enforcing
// emails.Validate (must render; verify/reset bodies must include {{.ActionURL}}).
func (o *Operations) PutEmailTemplate(ctx context.Context, projectID uuid.UUID, kind models.EmailTemplateKind, subject, body string) (*models.EffectiveEmailTemplate, error) {
	err := o.authorize(ctx, projectID, kind)
	if err != nil {
		return nil, err
	}

	err = Validate(Template{Kind: kind, Subject: subject, Body: body, Source: SourceOverride})
	if err != nil {
		return nil, err
	}

	saved, err := o.DB.UpsertEmailTemplate(ctx, db.UpsertEmailTemplateParams{ProjectID: projectID, Kind: kind, Subject: subject, Body: body})
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit_log.Event{
		Action:    models.AuditEmailTemplateUpdated,
		Target:    &saved.ID,
		ProjectID: &projectID,
		After:     audit_log.Fields{"kind": kind, "subject": saved.Subject, "body": saved.Body},
	})
	return new(effective(kind, saved)), nil
}

// DeleteEmailTemplate removes the project's override for a kind, restoring the default.
// Deleting a kind that has no override is a no-op (it was already the
// default).
func (o *Operations) DeleteEmailTemplate(ctx context.Context, projectID uuid.UUID, kind models.EmailTemplateKind) error {
	err := o.authorize(ctx, projectID, kind)
	if err != nil {
		return err
	}
	err = o.DB.DeleteEmailTemplate(ctx, db.DeleteEmailTemplateParams{ProjectID: projectID, Kind: kind})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, audit_log.Event{
		Action:    models.AuditEmailTemplateReset,
		ProjectID: &projectID,
		After:     audit_log.Fields{"kind": kind},
	})
	return nil
}
