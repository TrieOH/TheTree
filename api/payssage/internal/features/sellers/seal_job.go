package sellers

import (
	"context"

	"payssage/internal/seal"
	"payssage/ports"
)

// SealArgs encrypts the tokens saved before they were encrypted, and deletes
// connections nobody finished.
type SealArgs struct{}

func (SealArgs) Kind() string { return "sellers.seal" }

type SealWorker struct {
	sellers ports.SellerRepo
	states  ports.OAuthStateRepo
	vault   *seal.Vault
}

func NewSealWorker(sellers ports.SellerRepo, states ports.OAuthStateRepo, vault *seal.Vault) *SealWorker {
	return &SealWorker{sellers: sellers, states: states, vault: vault}
}

func (w *SealWorker) Work(ctx context.Context, _ SealArgs) error {
	plain, err := w.sellers.ListPlain(ctx)
	if err != nil {
		return err
	}
	for _, seller := range plain {
		sealed, err := w.vault.Seal(seller.Credentials)
		if err != nil {
			return err
		}
		// Not replaced means a refresh saved a new pair, already sealed.
		_, err = w.sellers.ReplaceCredentials(ctx, seller.ID, seller.App(), seller.Credentials, sealed)
		if err != nil {
			return err
		}
	}
	return w.states.DeleteExpired(ctx)
}
