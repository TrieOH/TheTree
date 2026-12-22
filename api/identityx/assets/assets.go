// Package assets embeds the built-in email templates into the binary.
// They are the default templates: projects may override them per kind via
// the email_templates table, and the override (or the default) is rendered
// at send time.
package assets

import (
	_ "embed"
	"html/template"
)

var (
	//go:embed emails/verify.html
	verifyEmailHTML string

	//go:embed emails/reset.html
	resetEmailHTML string

	//go:embed emails/tos.html
	tosEmailHTML string

	//go:embed emails/org_invite.html
	orgInviteEmailHTML string

	//go:embed emails/project_invite.html
	projectInviteEmailHTML string

	//go:embed emails/email_change_old.html
	emailChangeOldHTML string

	//go:embed emails/email_change_new.html
	emailChangeNewHTML string

	//go:embed emails/moderation.html
	moderationEmailHTML string

	//go:embed emails/verification.html
	verificationEmailHTML string
)

// Defaults are validated at init: a broken embedded template fails boot,
// not the first send.
func init() {
	for _, src := range []string{
		verifyEmailHTML, resetEmailHTML, tosEmailHTML,
		orgInviteEmailHTML, projectInviteEmailHTML,
		emailChangeOldHTML, emailChangeNewHTML, moderationEmailHTML, verificationEmailHTML,
	} {
		template.Must(template.New("default").Parse(src))
	}
}

// VerifyEmailBody returns the built-in verify-email template source.
func VerifyEmailBody() string { return verifyEmailHTML }

// ResetEmailBody returns the built-in reset-email template source.
func ResetEmailBody() string { return resetEmailHTML }

// TosEmailBody returns the built-in legal document notice's template source.
func TosEmailBody() string { return tosEmailHTML }

// OrgInviteEmailBody returns the built-in organization invitation template source.
func OrgInviteEmailBody() string { return orgInviteEmailHTML }

// ProjectInviteEmailBody returns the built-in project invitation template source.
func ProjectInviteEmailBody() string { return projectInviteEmailHTML }

// EmailChangeOldBody returns the built-in template sent to the actor's current
// email address during a dual-confirmation email change.
func EmailChangeOldBody() string { return emailChangeOldHTML }

// EmailChangeNewBody returns the built-in template sent to the actor's new
// email address during a dual-confirmation email change.
func EmailChangeNewBody() string { return emailChangeNewHTML }

// ModerationEmailBody returns the built-in template of an email about a ban
// or a warning.
func ModerationEmailBody() string { return moderationEmailHTML }

// VerificationEmailBody returns the built-in template of an email about a
// project's verification.
func VerificationEmailBody() string { return verificationEmailHTML }
