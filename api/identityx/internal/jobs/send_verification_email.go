package jobs

import (
	"context"
	"log/slog"

	"IdentityX/internal/emails"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"
)

// VerificationMailer renders and sends the emails about a project's
// verification.
type VerificationMailer struct {
	emailClient email.Sender
}

func NewVerificationMailer(emailClient email.Sender) *VerificationMailer {
	return &VerificationMailer{emailClient: emailClient}
}

// SendNotice tells a project's owner.
func (m *VerificationMailer) SendNotice(ctx context.Context, args emails.SendVerificationEmailArgs) error {
	subject, body, err := emails.RenderVerification(args)
	if err != nil {
		return err
	}
	return m.send(ctx, args.ToEmail, subject, body, string(args.Notice))
}

// SendConfirmation sends the link that confirms a support email.
func (m *VerificationMailer) SendConfirmation(ctx context.Context, args emails.SendSupportEmailConfirmationArgs) error {
	subject, body, err := emails.RenderSupportEmailConfirmation(args)
	if err != nil {
		return err
	}
	return m.send(ctx, args.ToEmail, subject, body, "support_email_confirmation")
}

func (m *VerificationMailer) send(ctx context.Context, to, subject, body, notice string) error {
	err := m.emailClient.Send(ctx, email.Message{To: []string{to}, Subject: subject, Body: body, HTML: true})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send an email about a project's verification",
			slog.String("notice", notice), telemetry.Err(err))
	}
	return err
}
