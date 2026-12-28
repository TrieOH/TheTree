package webhook_events

import (
	"context"

	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("webhook.forget", o.ForgetMessages)}
}

const forgetBatch = 1000

// ForgetMessages deletes what providers sent more than 90 days ago. Those
// messages can have the buyer in them.
func (o *Operations) ForgetMessages(ctx context.Context) error {
	for {
		n, err := o.DB.DeleteOldProviderMessages(ctx, forgetBatch)
		if err != nil || n < forgetBatch {
			return err
		}
	}
}
