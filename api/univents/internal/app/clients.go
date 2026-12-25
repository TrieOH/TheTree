package app

import (
	"context"
	"fmt"
	"uuid"

	"univents/internal/config"

	payssage "sdk/payssage"
)

// SetupPayssage builds the platform-authenticated Payssage client.
// PAYSSAGE_URL is server-to-server only; provider OAuth callbacks go directly
// to Payssage.
func SetupPayssage(cfg config.Config) *payssage.Client {
	return payssage.New(payssage.Config{
		BaseURL: cfg.PayssageURL,
		APIKey:  cfg.PayssageAPIKey,
	})
}

// VerifyPayssageWallet fails boot if the shared platform wallet is missing or
// Payssage is unreachable.
func VerifyPayssageWallet(ctx context.Context, client *payssage.Client, walletID uuid.UUID) error {
	_, err := client.GetWallet(ctx, walletID)
	if err != nil {
		return fmt.Errorf("payssage platform wallet check failed (PAYSSAGE_WALLET_ID): %w", err)
	}
	return nil
}
