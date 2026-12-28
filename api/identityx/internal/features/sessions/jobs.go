package sessions

import (
	"context"

	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("cleanup_blacklist", o.ForgetEnded)}
}

// ForgetEnded deletes the refresh tokens on the blacklist that expired: they
// are refused without being on it.
func (o *Operations) ForgetEnded(ctx context.Context) error {
	return o.DB.DeleteExpiredBlacklistEntries(ctx)
}
