package legal_documents_test

import (
	"strings"
	"testing"
	"time"

	"IdentityX/internal/emails"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/models"
)

func agreement(major int, content string) []legal_documents.PlatformDocument {
	return []legal_documents.PlatformDocument{{
		Kind: models.LegalProjectAgreement, Version: models.LegalVersion{Major: major}, Change: models.LegalMajor, Summary: "Changed.", Content: content,
	}}
}

// wantCovered checks that owners have the agreement on their list with
// nothing left to do.
func (f *fixture) wantCovered(t *testing.T, owners ...*models.Actor) {
	t.Helper()
	for _, owner := range owners {
		my, err := f.ops.GetMyLegalDocuments(as(t.Context(), owner))
		must(t, "status", err)
		if len(my.Items) != 1 || my.Items[0].NeedsAcceptance {
			t.Errorf("%s: %+v", *owner.Email, my)
		}
	}
}

// The agreement's notices go to the owners of projects it isn't accepted
// for, and to nobody else on the platform.
func TestAgreementNoticesReachOwnersOnlyRealDB(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	in := newInbox(t)
	mailer := f.mailer(in)
	// The fixture's owner has a project from before the agreement.
	f.exec(t, `UPDATE projects SET agreement_migrated_at = NOW()`)
	late := f.human(t, "late@example.com", nil)
	f.newProject(t, late, "lateproject")
	both := f.human(t, "both@example.com", nil)
	migrated := f.newProject(t, both, "oldone")
	f.exec(t, `UPDATE projects SET agreement_migrated_at = NOW() WHERE id = $1`, migrated.ID)
	f.newProject(t, both, "newone")
	boss := f.human(t, "boss@example.com", nil)
	_, err := f.r.PlatformRoles.Give(ctx, boss.ID, models.PlatformRoleSuperAdmin, nil)
	must(t, "super admin", err)
	f.newProject(t, boss, "bossproject")
	bystander := f.human(t, "bystander@example.com", nil)
	ex := f.human(t, "ex@example.com", nil)
	gone := f.newProject(t, ex, "goneproject")
	f.exec(t, `UPDATE projects SET deleted_at = NOW() WHERE id = $1`, gone.ID)

	told := func(kind string, want ...*models.Actor) {
		t.Helper()
		expect := map[string]bool{}
		for _, actor := range want {
			expect[*actor.Email] = true
		}
		for _, actor := range []*models.Actor{f.owner, f.user, late, both, boss, bystander, ex} {
			if got := len(f.notifications(t, actor, kind)) > 0; got != expect[*actor.Email] {
				t.Errorf("%s: %s has it = %v", kind, *actor.Email, got)
			}
		}
		f.exec(t, `DELETE FROM notifications`)
	}

	// The first version is announced in-app only.
	must(t, "publish 1.0", f.ops.SyncPlatformDocumentsWith(ctx, agreement(1, "one")))
	told(models.NotificationLegalPublished, late, both, boss)
	f.deliver(t, mailer)
	if got := in.to(); len(got) != 0 {
		t.Errorf("1.0 was emailed to %v", got)
	}

	first, err := f.r.Legal.GetCurrent(ctx, models.LegalProjectAgreement, nil)
	must(t, "current", err)
	stats, err := f.ops.GetPlatformLegalStats(as(ctx, boss), models.LegalProjectAgreement)
	must(t, "stats", err)
	if v := stats.Versions[0]; stats.ActiveUsers != 4 || v.Accepted != 1 || v.Pending != 2 {
		t.Errorf("1.0: %d owners, %d accepted, %d pending", stats.ActiveUsers, v.Accepted, v.Pending)
	}

	// Its reminder goes by email to who still has to accept.
	f.exec(t, `ALTER TABLE legal_documents DISABLE TRIGGER trg_legal_documents_immutable`)
	f.exec(t, `UPDATE legal_documents SET effective_at = NOW() + INTERVAL '3 days'`)
	f.exec(t, `ALTER TABLE legal_documents ENABLE TRIGGER trg_legal_documents_immutable`)
	must(t, "daily", f.ops.RunDaily(ctx))
	_, err = f.ops.AcceptPlatformLegalDocument(as(ctx, late), models.LegalProjectAgreement, first.Version.String(), nil)
	must(t, "accept", err)
	f.deliver(t, mailer)
	if got := strings.Join(in.to(), " "); got != "both@example.com" {
		t.Errorf("reminded %s", got)
	}
	my, err := f.ops.GetMyLegalDocuments(as(ctx, both))
	must(t, "status", err)
	if len(my.Items) != 1 || my.Items[0].Kind != models.LegalProjectAgreement || !my.Items[0].NeedsAcceptance || my.Blocked {
		t.Errorf("both: %+v", my)
	}
	f.wantCovered(t, f.owner, late, boss)
	my, err = f.ops.GetMyLegalDocuments(as(ctx, bystander))
	if err != nil || len(my.Items) != 0 {
		t.Errorf("who owns nothing has nothing to accept: %+v %v", my, err)
	}

	// A second major is for every owner, by email too, and a withdrawal says
	// so to all of them.
	must(t, "publish 2.0", f.ops.SyncPlatformDocumentsWith(ctx, agreement(2, "two")))
	told(models.NotificationLegalPublished, f.owner, late, both, boss)
	f.exec(t, `UPDATE projects SET deleted_at = NOW() WHERE owner_id = $1`, late.ID)
	f.deliver(t, mailer)
	if got := strings.Join(in.to(), " "); got != "boss@example.com both@example.com owner@example.com" {
		t.Errorf("announced to %s, but late owns nothing any more", got)
	}
	_, err = f.ops.WithdrawPlatformLegalDocument(as(ctx, boss), models.LegalProjectAgreement, "2.0")
	must(t, "withdraw", err)
	told(models.NotificationLegalWithdrawn, f.owner, both, boss)
	standing, err := f.r.Legal.ProjectAgreement(ctx, f.project.ID)
	if err != nil || standing.DueAt != nil {
		t.Errorf("a withdrawn major is still due: %+v %v", standing, err)
	}
}

func TestAgreementNoticeText(t *testing.T) {
	data := func(kind models.LegalDocumentKind) string {
		doc := &models.LegalDocument{Kind: kind, Version: models.LegalVersion{Major: 2}, Content: "Text", Summary: "New.", EffectiveAt: time.Now()}
		d, err := emails.LegalData(emails.LegalScope{Name: "IdentityX"}, doc, models.LegalReminder)
		must(t, "data", err)
		tpl, err := emails.ResolveTemplate(t.Context(), nil, nil, models.TosEmailTemplateKind)
		must(t, "template", err)
		subject, body, err := emails.Render(tpl, d)
		must(t, "render", err)
		return subject + body
	}
	const projects, account = "nobody can sign in to your projects", "may block your account"
	if got := data(models.LegalProjectAgreement); !strings.Contains(got, projects) || strings.Contains(got, account) || !strings.Contains(got, "Project Agreement") {
		t.Errorf("the agreement's notice: %s", got)
	}
	if got := data(models.LegalTerms); strings.Contains(got, projects) || !strings.Contains(got, account) {
		t.Errorf("the terms' notice: %s", got)
	}
}
