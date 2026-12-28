package transfers

import (
	"context"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("transfers.expire", o.ExpirePending)}
}

// ExpirePending ends the transfers nobody answered in time.
func (o *Operations) ExpirePending(ctx context.Context) error {
	ids, err := o.DB.ExpireOwnershipTransfers(ctx)
	if err != nil {
		return err
	}
	return resolveOffers(ctx, o.DB, ids, models.TransferExpired)
}
