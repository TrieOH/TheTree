package intents

import (
	"context"
	"payssage/gen/errs"
	"payssage/models"
)

// attemptFingerprints name the order and the buyer of a card payment, inside
// one side of one wallet, so an attack on a wallet never blocks another.
func (o *Operations) attemptFingerprints(intent *models.Intent, charge *models.Charge) [][]byte {
	if charge.Method != models.PaymentMethodCard {
		return nil
	}
	scope := intent.WalletID.String()
	if intent.Sandbox {
		scope += "/sandbox"
	}
	prints := [][]byte{
		o.Vault.Fingerprint(scope, "document", charge.Buyer.DocumentDigits()),
		o.Vault.Fingerprint(scope, "email", string(charge.Buyer.Email)),
	}
	if intent.ExternalID != nil && *intent.ExternalID != "" {
		prints = append(prints, o.Vault.Fingerprint(scope, "order", *intent.ExternalID))
	}
	return prints
}

// checkCardLimit refuses more cards than the wallet lets be refused in a day:
// past that it looks like someone trying stolen ones. It needs a transaction.
func (o *Operations) checkCardLimit(ctx context.Context, wallet *models.Wallet, fingerprints [][]byte) error {
	if len(fingerprints) == 0 {
		return nil
	}
	// Counted one at a time per wallet, so sending many at once doesn't help.
	err := o.DB.LockIntentExternalID(ctx, orderKey(wallet.ID, "card attempts"))
	if err != nil {
		return err
	}
	refused, err := o.DB.CountRefusedCards(ctx, fingerprints)
	if err != nil {
		return err
	}
	if refused >= wallet.CardAttemptLimit {
		return errs.ErrTooManyCards
	}
	return nil
}
