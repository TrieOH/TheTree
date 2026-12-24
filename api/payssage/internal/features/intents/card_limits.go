package intents

import (
	"context"
	"payssage/errs"
	"payssage/models"
	"uuid"
)

// maxRefusedCards is how many cards can be refused in a day for one order or
// one buyer. Past that it looks like someone trying stolen cards.
const maxRefusedCards = 5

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
		o.Vault.Fingerprint(scope, "email", charge.Buyer.Email),
	}
	if intent.ExternalID != nil && *intent.ExternalID != "" {
		prints = append(prints, o.Vault.Fingerprint(scope, "order", *intent.ExternalID))
	}
	return prints
}

// checkCardLimit needs a transaction.
func (o *Operations) checkCardLimit(ctx context.Context, walletID uuid.UUID, fingerprints [][]byte) error {
	if len(fingerprints) == 0 {
		return nil
	}
	// Counted one at a time per wallet, so sending many at once doesn't help.
	err := o.Intents.LockExternalID(ctx, walletID, "card attempts")
	if err != nil {
		return err
	}
	refused, err := o.Intents.CountRefusedCards(ctx, fingerprints)
	if err != nil {
		return err
	}
	if refused >= maxRefusedCards {
		return errs.ErrTooManyCards
	}
	return nil
}
