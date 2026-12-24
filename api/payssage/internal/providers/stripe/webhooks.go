package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

// signatureAge is how old a signed webhook can be, so a copied one can't be
// sent again later.
const signatureAge = 5 * time.Minute

// VerifySignature checks Stripe-Signature, "t=<unix>,v1=<hex>": an
// HMAC-SHA256 of "<t>.<raw body>". There can be several v1 while a secret is
// being replaced.
func (p *Provider) VerifySignature(_ context.Context, r *http.Request, rawBody []byte) error {
	header := r.Header.Get("Stripe-Signature")
	if header == "" {
		return &errs.MissingParamError{In: "header", Name: "Stripe-Signature"}
	}
	var timestamp string
	var signatures []string
	for part := range strings.SplitSeq(header, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch name {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	mac := hmac.New(sha256.New, []byte(p.app.WebhookSecret))
	_, _ = fmt.Fprintf(mac, "%s.%s", timestamp, rawBody)
	want := []byte(hex.EncodeToString(mac.Sum(nil)))
	sent, _ := strconv.ParseInt(timestamp, 10, 64)
	for _, signature := range signatures {
		if hmac.Equal([]byte(signature), want) && time.Since(time.Unix(sent, 0)).Abs() < signatureAge {
			return nil
		}
	}
	return errs.ErrWebhookSignatureMismatch
}

func (p *Provider) Parse(ctx context.Context, _ *http.Request, rawBody []byte) (*models.ProviderNews, error) {
	var event struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Account string `json:"account"`
		Data    struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	err := json.Unmarshal(rawBody, &event)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrWebhookPayloadInvalid, err)
	}
	switch {
	case event.Type == "account.application.deauthorized":
		return &models.ProviderNews{AccountGone: event.Account}, nil
	case event.Type == "account.updated":
		var a account
		err = json.Unmarshal(event.Data.Object, &a)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errs.ErrWebhookPayloadInvalid, err)
		}
		return &models.ProviderNews{Account: new(a.seller())}, nil
	case !strings.HasPrefix(event.Type, "payment_intent.") && !strings.HasPrefix(event.Type, "charge."):
		return nil, &errs.UnhandledWebhookEventError{EventType: event.Type}
	}

	// A payment's own events have it as the object. Charges and disputes only
	// name it, and a dispute doesn't carry our metadata.
	var object struct {
		ID            string            `json:"id"`
		PaymentIntent string            `json:"payment_intent"`
		Metadata      map[string]string `json:"metadata"`
	}
	err = json.Unmarshal(event.Data.Object, &object)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrWebhookPayloadInvalid, err)
	}
	paymentID := object.PaymentIntent
	if strings.HasPrefix(event.Type, "payment_intent.") {
		paymentID = object.ID
	}
	intent, err := p.find(ctx, event.Account, paymentID, object.Metadata["intent_id"])
	if err != nil {
		return nil, err
	}
	err = p.refresh(ctx, intent, event.Account, paymentID)
	if err != nil {
		return nil, err
	}
	// Stripe's message has the buyer in it, so only its names are kept.
	kept, err := json.Marshal(map[string]any{"id": event.ID, "type": event.Type, "account": event.Account, "data": map[string]any{"object": map[string]any{"id": object.ID}}})
	return &models.ProviderNews{Payment: intent, Payload: kept}, err
}

// find is the intent a webhook is about. Its metadata finds one whose answer
// hasn't been saved yet. The seller has to be the account it came from.
func (p *Provider) find(ctx context.Context, accountID, paymentID, intentID string) (*models.Intent, error) {
	notFound := &errs.WebhookIntentNotFoundError{PaymentID: paymentID}
	intent, err := p.db.GetIntentByProviderTransactionID(ctx, sqlc.GetIntentByProviderTransactionIDParams{Provider: Name, Sandbox: p.app.Sandbox, TransactionID: paymentID})
	if errors.Is(err, database.ErrNotFound) {
		id, bad := uuid.Parse(intentID)
		if bad != nil {
			return nil, notFound
		}
		intent, err = p.db.GetIntentByID(ctx, id)
	}
	if errors.Is(err, database.ErrNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	seller, err := p.seller(ctx, intent.SellerID)
	if err != nil {
		return nil, err
	}
	other := intent.TransactionID() != "" && intent.TransactionID() != paymentID
	if intent.Provider != Name || intent.Sandbox != p.app.Sandbox || seller.ProviderUserID != accountID || other {
		return nil, notFound
	}
	return intent, nil
}
