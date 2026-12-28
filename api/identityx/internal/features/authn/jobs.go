package authn

import (
	"context"

	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("cleanup_action_tokens", o.ForgetExpired)}
}

// ForgetExpired deletes the single-use tokens and the requests to change an
// email that expired, used or not.
func (o *Operations) ForgetExpired(ctx context.Context) error {
	err := o.ActionTokens.DeleteExpired(ctx)
	if err != nil {
		return err
	}
	return o.DB.DeleteExpiredEmailChangeRequests(ctx)
}
