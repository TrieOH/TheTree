package jobs

import (
	"context"

	"payssage/ports"
)

// ForgetMessagesArgs deletes what providers sent more than 90 days ago. Those
// messages can have the buyer in them.
type ForgetMessagesArgs struct{}

func (ForgetMessagesArgs) Kind() string { return "webhook.forget" }

const forgetBatch = 1000

type ForgetMessagesWorker struct{ events ports.WebhookEventRepo }

func NewForgetMessagesWorker(events ports.WebhookEventRepo) *ForgetMessagesWorker {
	return &ForgetMessagesWorker{events: events}
}

func (w *ForgetMessagesWorker) Work(ctx context.Context, _ ForgetMessagesArgs) error {
	for {
		n, err := w.events.DeleteOldMessages(ctx, forgetBatch)
		if err != nil || n < forgetBatch {
			return err
		}
	}
}
