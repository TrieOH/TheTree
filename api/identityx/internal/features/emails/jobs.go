package emails

import (
	"context"
	"log/slog"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Jobs are the emails, one job each. Whoever wants one sent queues it.
func (o *Operations) Jobs() jobs.List {
	return jobs.List{
		jobs.On("auth_email.send", o.SendAuth),
		jobs.On("email_change.send", o.SendEmailChange),
		jobs.On("moderation_email.send", o.SendModeration),
		jobs.On("verification_email.send", o.SendVerification),
		jobs.On("support_email_confirmation.send", o.SendSupportConfirmation),
		jobs.On("invitation.send", o.SendInvitation),
	}
}

// SendAuth sends a verify or reset email. Its token was made and saved by the
// request, so sending again after a failure uses the same one, and it still
// works only once.
func (o *Operations) SendAuth(ctx context.Context, args models.AuthEmail) error {
	kind := models.EmailTemplateKind(args.TemplateKind)
	tpl, err := ResolveTemplate(ctx, o.DB, args.ProjectID, kind)
	if err != nil {
		return err
	}
	subject, body, err := Render(tpl, Data{
		ActionURL:     ActionURL(args.BaseDomain, kind, args.ProjectID, args.Token),
		ProjectName:   args.ProjectName,
		Expiry:        args.Expiry,
		ProjectDomain: DomainHost(args.BaseDomain),
		Email:         args.ToEmail,
	})
	if err != nil {
		return err
	}
	return o.send(ctx, "auth_email.send", args.ToEmail, subject, body)
}

// SendEmailChange asks one of the two addresses of an email change to confirm it.
func (o *Operations) SendEmailChange(ctx context.Context, args models.EmailChangeEmail) error {
	subject, body, err := RenderEmailChange(args)
	if err != nil {
		return err
	}
	return o.send(ctx, "email_change.send", args.ToEmail, subject, body)
}

// SendModeration tells somebody about a ban or a warning.
func (o *Operations) SendModeration(ctx context.Context, args models.ModerationEmail) error {
	subject, body, err := RenderModeration(args)
	if err != nil {
		return err
	}
	return o.send(ctx, "moderation_email.send", args.ToEmail, subject, body)
}

// SendVerification tells a project's owner about its verification.
func (o *Operations) SendVerification(ctx context.Context, args models.VerificationEmail) error {
	subject, body, err := RenderVerification(args)
	if err != nil {
		return err
	}
	return o.send(ctx, "verification_email.send", args.ToEmail, subject, body)
}

// SendSupportConfirmation asks a project's support address to confirm it.
func (o *Operations) SendSupportConfirmation(ctx context.Context, args models.SupportEmailConfirmation) error {
	subject, body, err := RenderSupportEmailConfirmation(args)
	if err != nil {
		return err
	}
	return o.send(ctx, "support_email_confirmation.send", args.ToEmail, subject, body)
}

// SendInvitation sends an invitation.
func (o *Operations) SendInvitation(ctx context.Context, args models.InvitationEmail) error {
	subject, body, err := RenderInvitation(args)
	if err != nil {
		return err
	}
	return o.send(ctx, "invitation.send", args.ToEmail, subject, body)
}

// send delivers one HTML email and logs a failure, which the queue retries.
func (o *Operations) send(ctx context.Context, name, to, subject, body string) error {
	err := o.Email.Send(ctx, email.Message{To: []string{to}, Subject: subject, Body: body, HTML: true})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send email", slog.String("kind", name), slog.String("to", to), telemetry.Err(err))
	}
	return err
}
