package sellers

import (
	"context"

	"payssage/gen/db"

	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("sellers.seal", o.Seal)}
}

// Seal encrypts the tokens saved before they were encrypted, and deletes
// connections nobody finished.
func (o *Operations) Seal(ctx context.Context) error {
	plain, err := o.DB.ListPlainSellers(ctx)
	if err != nil {
		return err
	}
	for _, seller := range plain {
		sealed, err := o.Vault.Seal(seller.Credentials)
		if err != nil {
			return err
		}
		// Not replaced means a refresh saved a new pair, already sealed.
		_, err = o.DB.ReplaceSellerCredentials(ctx, db.ReplaceSellerCredentialsParams{
			SellerID: seller.ID, Sandbox: seller.Sandbox, CollectorID: seller.CollectorID, OldCredentials: seller.Credentials, Credentials: sealed,
		})
		if err != nil {
			return err
		}
	}
	return o.DB.DeleteExpiredOAuthStates(ctx)
}
