package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"payssage/errs"
	"payssage/models"
	"slices"
	"strconv"
	"strings"
	"time"
)

type paymentIntent struct {
	ID               string            `json:"id"`
	Status           string            `json:"status"`
	Metadata         map[string]string `json:"metadata"`
	LastPaymentError *struct {
		Code        string `json:"code"`
		DeclineCode string `json:"decline_code"`
	} `json:"last_payment_error"`
	NextAction *struct {
		Pix *struct {
			Data      string `json:"data"`
			ExpiresAt int64  `json:"expires_at"`
		} `json:"pix_display_qr_code"`
		Redirect *struct {
			URL string `json:"url"`
		} `json:"redirect_to_url"`
	} `json:"next_action"`
	// LatestCharge is only an ID unless it was asked to be expanded.
	LatestCharge json.RawMessage `json:"latest_charge"`
}

type charge struct {
	ID             string `json:"id"`
	AmountRefunded int64  `json:"amount_refunded"`
	Refunded       bool   `json:"refunded"`
	Disputed       bool   `json:"disputed"`
	Created        int64  `json:"created"`
	ApplicationFee *struct {
		Amount         int64 `json:"amount"`
		AmountRefunded int64 `json:"amount_refunded"`
	} `json:"application_fee"`
	BalanceTransaction *struct {
		Net         int64 `json:"net"`
		AvailableOn int64 `json:"available_on"`
	} `json:"balance_transaction"`
	Refunds struct {
		Data []refund `json:"data"`
	} `json:"refunds"`
}

type refund struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"`
	Status string `json:"status"`
}

// paymentData is what Payssage keeps of a payment, beside the neutral fields.
type paymentData struct {
	TransactionID          string  `json:"transaction_id"`
	OrderStatus            string  `json:"order_status"`
	NetReceivedAmountCents *int64  `json:"net_received_amount_cents,omitempty"`
	MoneyReleaseDate       *string `json:"money_release_date,omitempty"`
}

func (p *Provider) Checkout(ctx context.Context, intent *models.Intent, c *models.Charge) error {
	seller, err := p.sellers.GetByID(ctx, intent.SellerID, p.app.AppKey)
	if err != nil {
		return err
	}
	params := url.Values{
		"amount": {strconv.FormatInt(intent.AmountCents, 10)}, "currency": {strings.ToLower(intent.Currency)}, "confirm": {"true"},
		"payment_method_types[0]": {string(c.Method)}, "metadata[intent_id]": {intent.ID.String()},
	}
	if intent.FeeCents > 0 {
		params.Set("application_fee_amount", strconv.FormatInt(intent.FeeCents, 10))
	}
	if intent.ExternalID != nil {
		params.Set("metadata[order_id]", *intent.ExternalID)
	}
	if c.Method == models.PaymentMethodPix {
		setPix(params, intent, &c.Buyer)
	} else {
		if c.Card.Installments > 1 {
			return errs.ErrNoInstallments
		}
		params.Set("payment_method", c.Card.Token)
		params.Set("return_url", p.ReturnURL)
		if c.Card.ReturnURL != "" {
			params.Set("return_url", c.Card.ReturnURL)
		}
		if c.Card.ThreeDSecure {
			params.Set("payment_method_options[card][request_three_d_secure]", "any")
		}
	}

	var made paymentIntent
	err = p.call(ctx, request{
		method: http.MethodPost, url: p.APIURL + "/v1/payment_intents", account: seller.ProviderUserID, key: intent.ID.String(), params: params,
	}, &made)
	if refused, ok := errors.AsType[*refusedError](err); ok {
		made, err = refused.payment, nil
	}
	if err != nil {
		return err
	}
	return p.apply(ctx, intent, seller.ProviderUserID, &made)
}

func setPix(params url.Values, intent *models.Intent, buyer *models.Buyer) {
	params.Set("payment_method_data[type]", "pix")
	params.Set("payment_method_data[billing_details][email]", buyer.Email)
	params.Set("payment_method_data[billing_details][name]", buyer.Name)
	params.Set("payment_method_data[billing_details][tax_id]", buyer.DocumentDigits())
	if intent.ExpiresAt != nil {
		// Stripe takes a minute to two weeks. Payssage cancels at the
		// deadline itself in any case.
		seconds := min(max(int64(time.Until(*intent.ExpiresAt).Seconds()), 60), 14*24*60*60)
		params.Set("payment_method_options[pix][expires_after_seconds]", strconv.FormatInt(seconds, 10))
	}
}

var expanded = []string{"latest_charge.balance_transaction", "latest_charge.application_fee", "latest_charge.refunds"}

// Refresh reads the payment. One whose answer was lost is found by the intent
// ID we put in its metadata.
func (p *Provider) Refresh(ctx context.Context, intent *models.Intent) error {
	seller, err := p.sellers.GetByID(ctx, intent.SellerID, p.app.AppKey)
	if err != nil {
		return err
	}
	if !seller.Linked() {
		return &errs.WebhookSellerTokenMissingError{SellerID: seller.ID, IntentID: intent.ID}
	}
	if id := intent.TransactionID(); id != "" {
		return p.refresh(ctx, intent, seller.ProviderUserID, id)
	}
	var found struct {
		Data []paymentIntent `json:"data"`
	}
	params := url.Values{"query": {"metadata['intent_id']:'" + intent.ID.String() + "'"}}
	for i, field := range expanded {
		params.Set("expand["+strconv.Itoa(i)+"]", "data."+field)
	}
	err = p.call(ctx, request{method: http.MethodGet, url: p.APIURL + "/v1/payment_intents/search", account: seller.ProviderUserID, params: params}, &found)
	if err != nil {
		return err
	}
	if len(found.Data) == 0 {
		return errs.ErrNoPaymentAtProvider
	}
	return p.apply(ctx, intent, seller.ProviderUserID, &found.Data[0])
}

func (p *Provider) refresh(ctx context.Context, intent *models.Intent, accountID, id string) error {
	params := url.Values{}
	for i, field := range expanded {
		params.Set("expand["+strconv.Itoa(i)+"]", field)
	}
	var read paymentIntent
	err := p.call(ctx, request{method: http.MethodGet, url: p.APIURL + "/v1/payment_intents/" + url.PathEscape(id), account: accountID, params: params}, &read)
	if err != nil {
		return err
	}
	return p.apply(ctx, intent, accountID, &read)
}

func (p *Provider) CancelPendingPayment(ctx context.Context, intent *models.Intent) error {
	id := intent.TransactionID()
	if id == "" {
		return errs.ErrNoTransactionToCancel
	}
	seller, err := p.sellers.GetByID(ctx, intent.SellerID, p.app.AppKey)
	if err != nil {
		return err
	}
	if !seller.Linked() {
		return &errs.SellerRevokedError{SellerID: seller.ID, Op: "cancel"}
	}
	var cancelled paymentIntent
	err = p.call(ctx, request{
		method: http.MethodPost, url: p.APIURL + "/v1/payment_intents/" + url.PathEscape(id) + "/cancel", account: seller.ProviderUserID, key: intent.ID.String() + "-cancel",
	}, &cancelled)
	if err != nil {
		return err
	}
	return p.apply(ctx, intent, seller.ProviderUserID, &cancelled)
}

// Refund gives money back, and our cut in proportion: Stripe would keep the
// cut by default, and MercadoPago returns it.
func (p *Provider) Refund(ctx context.Context, intent *models.Intent, r *models.Refund) (*models.ProviderRefund, error) {
	id := intent.TransactionID()
	if id == "" {
		return nil, errs.ErrNoTransactionToRefund
	}
	seller, err := p.sellers.GetByID(ctx, intent.SellerID, p.app.AppKey)
	if err != nil {
		return nil, err
	}
	if !seller.Linked() {
		return nil, &errs.SellerRevokedError{SellerID: seller.ID, Op: "refund"}
	}
	params := url.Values{"payment_intent": {id}, "amount": {strconv.FormatInt(r.AmountCents, 10)}, "metadata[refund_id]": {r.ID.String()}}
	if intent.FeeCents > 0 {
		params.Set("refund_application_fee", "true")
	}
	var made refund
	err = p.call(ctx, request{method: http.MethodPost, url: p.APIURL + "/v1/refunds", account: seller.ProviderUserID, key: r.ID.String(), params: params}, &made)
	if err != nil {
		return nil, err
	}
	if made.Status == "pending" {
		// A Pix's takes some seconds. The same key only repeats this first
		// answer, so how it ended is read apart.
		err = p.call(ctx, request{method: http.MethodGet, url: p.APIURL + "/v1/refunds/" + url.PathEscape(made.ID), account: seller.ProviderUserID}, &made)
		if err != nil {
			return nil, errs.ErrRefundNotDone
		}
	}
	switch made.Status {
	case "succeeded":
		return &models.ProviderRefund{ID: made.ID, AmountCents: made.Amount}, nil
	case "failed", "canceled":
		return nil, &errs.ProviderError{Provider: Name, Status: http.StatusBadRequest, Message: "the refund failed at Stripe"}
	}
	return nil, errs.ErrRefundNotDone
}

// apply copies a payment, as Stripe tells it, onto its intent.
func (p *Provider) apply(ctx context.Context, intent *models.Intent, accountID string, pi *paymentIntent) error {
	data := paymentData{TransactionID: pi.ID, OrderStatus: pi.Status}
	status, detail := statusOf(pi, intent.Method)
	intent.Pix, intent.NextAction = nil, nil
	if next := pi.NextAction; next != nil && next.Pix != nil {
		intent.Pix = &models.Pix{QRCode: next.Pix.Data, ExpiresAt: new(time.Unix(next.Pix.ExpiresAt, 0))}
	} else if next != nil && next.Redirect != nil {
		intent.NextAction = &models.NextAction{Type: models.NextActionThreeDSecure, URL: next.Redirect.URL}
	}

	var c charge
	if json.Unmarshal(pi.LatestCharge, &c) == nil && status == models.IntentStatusSucceeded {
		applyCharge(intent, &c, &data)
		// Stripe says refunded while a Pix's refund can still fail.
		if c.Refunded && !slices.ContainsFunc(c.Refunds.Data, func(r refund) bool { return r.Status == "pending" }) {
			status = models.IntentStatusRefunded
		}
	} else {
		c = charge{}
	}
	if c.Disputed {
		dispute, err := p.dispute(ctx, accountID, pi.ID)
		if err != nil {
			return err
		}
		intent.ProviderDispute = dispute
		if dispute != nil && dispute.Status == models.DisputeStatusLost {
			status = models.IntentStatusChargedBack
		}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal provider data: %w", err)
	}
	intent.ProviderData, intent.Status, intent.StatusDetail = raw, status, detail
	return nil
}

// applyCharge copies what a paid payment cost and gave. Stripe leaves the fees
// out for some seconds after a Pix is paid.
func applyCharge(intent *models.Intent, c *charge, data *paymentData) {
	intent.PaidAt = new(time.Unix(c.Created, 0))
	if fee := c.ApplicationFee; fee != nil {
		intent.FeeReceivedCents, intent.FeeRefundedCents = &fee.Amount, fee.AmountRefunded
	} else if intent.FeeCents == 0 {
		intent.FeeReceivedCents = new(int64(0))
	}
	if b := c.BalanceTransaction; b != nil {
		data.NetReceivedAmountCents = &b.Net
		data.MoneyReleaseDate = new(time.Unix(b.AvailableOn, 0).UTC().Format(time.RFC3339))
	}
	intent.ProviderRefunds = refundsOf(c, intent.FeeRefundedCents)
}

// refundsOf splits what went back of our cut over the refunds: Stripe only
// tells the total.
func refundsOf(c *charge, feeRefunded int64) []models.ProviderRefund {
	refunds := make([]models.ProviderRefund, 0, len(c.Refunds.Data))
	for _, r := range c.Refunds.Data {
		if r.Status == "succeeded" && c.AmountRefunded > 0 {
			refunds = append(refunds, models.ProviderRefund{ID: r.ID, AmountCents: r.Amount, FeeCents: feeRefunded * r.Amount / c.AmountRefunded})
		}
	}
	return refunds
}

func statusOf(pi *paymentIntent, method *models.PaymentMethod) (models.IntentStatus, *models.IntentStatusDetail) {
	switch pi.Status {
	case "succeeded":
		return models.IntentStatusSucceeded, nil
	case "processing":
		return models.IntentStatusProcessing, nil
	case "canceled":
		return models.IntentStatusCancelled, nil
	case "requires_payment_method":
		if method != nil && *method == models.PaymentMethodPix {
			return models.IntentStatusCancelled, nil // out of time
		}
		detail := models.StatusDetailOther
		if e := pi.LastPaymentError; e != nil {
			for _, code := range []string{e.DeclineCode, e.Code} {
				if known, ok := details[code]; ok {
					detail = known
					break
				}
			}
		}
		return models.IntentStatusRejected, &detail
	}
	return models.IntentStatusPending, nil
}

// details are Stripe's reasons for refusing a card, in our words.
var details = map[string]models.IntentStatusDetail{
	"insufficient_funds": models.StatusDetailInsufficientFunds,
	"incorrect_cvc":      models.StatusDetailInvalidSecurityCode, "invalid_cvc": models.StatusDetailInvalidSecurityCode,
	"expired_card":     models.StatusDetailExpiredCard,
	"incorrect_number": models.StatusDetailInvalidCard, "invalid_number": models.StatusDetailInvalidCard,
	"invalid_expiry_month": models.StatusDetailInvalidCard, "invalid_expiry_year": models.StatusDetailInvalidCard,
	"fraudulent": models.StatusDetailHighRisk, "highest_risk_level": models.StatusDetailHighRisk,
	"lost_card": models.StatusDetailCardDisabled, "stolen_card": models.StatusDetailCardDisabled, "card_not_supported": models.StatusDetailCardDisabled,
}

func (p *Provider) dispute(ctx context.Context, accountID, paymentID string) (*models.Dispute, error) {
	var list struct {
		Data []struct {
			ID              string `json:"id"`
			Amount          int64  `json:"amount"`
			Reason          string `json:"reason"`
			Status          string `json:"status"`
			EvidenceDetails struct {
				DueBy int64 `json:"due_by"`
			} `json:"evidence_details"`
		} `json:"data"`
	}
	err := p.call(ctx, request{method: http.MethodGet, url: p.APIURL + "/v1/disputes", account: accountID, params: url.Values{"payment_intent": {paymentID}}}, &list)
	if err != nil || len(list.Data) == 0 {
		return nil, err
	}
	d := list.Data[0]
	status := models.DisputeStatusOpened
	switch d.Status {
	case "won", "warning_closed":
		status = models.DisputeStatusWon
	case "lost":
		status = models.DisputeStatusLost
	}
	dispute := &models.Dispute{ProviderDisputeID: d.ID, AmountCents: d.Amount, Status: status, Reason: d.Reason}
	if d.EvidenceDetails.DueBy > 0 {
		dispute.RespondBy = new(time.Unix(d.EvidenceDetails.DueBy, 0))
	}
	return dispute, nil
}
