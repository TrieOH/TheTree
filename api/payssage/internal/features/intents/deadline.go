package intents

import (
	"encoding/json"
	"payssage/errs"
	"payssage/models"
	"time"
)

// pixDeadline is how long a Pix waits when neither the app nor the wallet
// says.
const pixDeadline = 30 * time.Minute

// deadline is when a new payment expires: what the app asked for, else the
// wallet's default. A card without either has none.
func deadline(wallet *models.Wallet, payload models.CreateIntentInput) (*time.Time, error) {
	now := time.Now()
	if payload.ExpiresAt != nil {
		if !payload.ExpiresAt.After(now) {
			return nil, errs.ErrDeadlineInThePast
		}
		return payload.ExpiresAt, nil
	}
	if wallet.DefaultDeadlineMinutes != nil {
		return new(now.Add(time.Duration(*wallet.DefaultDeadlineMinutes) * time.Minute)), nil
	}
	var data struct {
		Method string `json:"payment_method_id"`
	}
	_ = json.Unmarshal(payload.CheckoutData, &data)
	if data.Method == "pix" {
		return new(now.Add(pixDeadline)), nil
	}
	return nil, nil //nolint:nilnil // no deadline is an answer
}
