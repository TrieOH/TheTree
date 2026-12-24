package email_templates

import (
	"context"
	"errors"
	"testing"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"
)

// newAdminOps is the operations, a context signed in as a project's admin,
// and the project.
func newAdminOps(t *testing.T) (*Operations, context.Context, *models.Project) {
	t.Helper()
	w := testseed.New(t)
	project, admin := w.AProject("acme"), w.Actor("admin@acme.com")
	w.ProjectMember(project, admin, models.ProjectRoleAdmin)
	return New(Deps{DB: w.DB, Authz: w.Authz, Audit: w.Audit}), testseed.As(admin), project
}

func TestUpsertRejectsTemplateWithoutActionURL(t *testing.T) {
	ops, ctx, project := newAdminOps(t)

	_, err := ops.PutEmailTemplate(ctx, project.ID, models.VerifyEmailTemplateKind,
		"Verify your email",
		"<p>Please verify your account by clicking the link in your email client.</p>",
	)
	if err == nil || !errors.Is(err, errs.ErrTemplateMissingActionURL) {
		t.Fatalf("template without {{.ActionURL}} must be rejected, got %v", err)
	}
}

func TestUpsertRejectsBrokenTemplate(t *testing.T) {
	ops, ctx, project := newAdminOps(t)

	_, err := ops.PutEmailTemplate(ctx, project.ID, models.VerifyEmailTemplateKind,
		"Verify your email",
		"<a href=\"{{.ActionURL\">verify</a>",
	)
	if err == nil {
		t.Fatal("unparseable template must be rejected")
	}
}

func TestUpsertAcceptsValidTemplateAndPersists(t *testing.T) {
	ops, ctx, project := newAdminOps(t)

	out, err := ops.PutEmailTemplate(ctx, project.ID, models.VerifyEmailTemplateKind,
		"Welcome to Acme",
		"<p>Hi!</p><p><a href=\"{{.ActionURL}}\">Confirm my email</a></p>",
	)
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if out.Source != "override" || out.Kind != models.VerifyEmailTemplateKind {
		t.Fatalf("unexpected effective template: %+v", out)
	}
	stored, err := ops.GetEmailTemplate(ctx, project.ID, models.VerifyEmailTemplateKind)
	if err != nil || *stored != *out {
		t.Fatalf("read back %+v, %v; want %+v", stored, err, out)
	}
}

func TestGetFallsBackToDefault(t *testing.T) {
	ops, ctx, project := newAdminOps(t)

	out, err := ops.GetEmailTemplate(ctx, project.ID, models.ResetEmailTemplateKind)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.Source != "default" {
		t.Fatalf("source = %q, want default", out.Source)
	}
	if out.Body == "" {
		t.Fatal("default body is empty")
	}
}
