package jobs

import (
	"context"
	"log/slog"

	"IdentityX/internal/emails"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"
)

// SendModerationEmailWorker renders and sends an email about a ban or a
// warning.
type SendModerationEmailWorker struct {
	emailClient email.Sender
}

func NewSendModerationEmailWorker(emailClient email.Sender) *SendModerationEmailWorker {
	return &SendModerationEmailWorker{emailClient: emailClient}
}

func (w *SendModerationEmailWorker) Work(ctx context.Context, args emails.SendModerationEmailArgs) error {
	subject, body, err := emails.RenderModeration(args)
	if err != nil {
		return err
	}
	err = w.emailClient.Send(ctx, email.Message{To: []string{args.ToEmail}, Subject: subject, Body: body, HTML: true})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send a moderation email",
			slog.String("notice", string(args.Notice)), telemetry.Err(err))
	}
	return err
}
