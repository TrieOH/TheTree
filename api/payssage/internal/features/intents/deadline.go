package intents

import (
	"payssage/gen/errs"
	"payssage/models"
	"time"
)

// pixDeadline is how long a Pix waits when neither the app nor the wallet
// says.
const pixDeadline = 30 * time.Minute

// deadline is when a new payment expires: what the app asked for, else the
// wallet's default. A card without either has none.
func deadline(wallet *models.Wallet, askedFor *time.Time, method models.PaymentMethod) (*time.Time, error) {
	now := time.Now()
	if askedFor != nil {
		if !askedFor.After(now) {
			return nil, errs.ErrDeadlineInThePast
		}
		return askedFor, nil
	}
	if wallet.DefaultDeadlineMinutes != nil {
		return new(now.Add(time.Duration(*wallet.DefaultDeadlineMinutes) * time.Minute)), nil
	}
	if method == models.PaymentMethodPix {
		return new(now.Add(pixDeadline)), nil
	}
	return nil, nil //nolint:nilnil // no deadline is an answer
}
