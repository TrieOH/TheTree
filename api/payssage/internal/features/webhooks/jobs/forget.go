package jobs

import (
	"context"
)

// ForgetJob deletes what providers sent more than 90 days ago. Those
// messages can have the buyer in them.
const ForgetJob = "webhook.forget"

const forgetBatch = 1000

func (d Deps) Forget(ctx context.Context) error {
	for {
		n, err := d.DB.DeleteOldProviderMessages(ctx, forgetBatch)
		if err != nil || n < forgetBatch {
			return err
		}
	}
}
