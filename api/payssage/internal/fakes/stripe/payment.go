package stripe

import (
	"embed"
	"encoding/json"
	"fmt"
	"time"
)

//go:embed answers/*.json
var answers embed.FS

// Outcome is what happens to a payment.
type Outcome string

const (
	Approved  Outcome = "approved" // a card approved, or a Pix paid
	Pending   Outcome = "pending"
	Declined  Outcome = "generic_decline"
	NoMoney   Outcome = "insufficient_funds"
	WrongCode Outcome = "incorrect_cvc"
	OldCard   Outcome = "expired_card"
	HighRisk  Outcome = "fraudulent"
	NeedsBank Outcome = "needs_bank" // 3-D Secure
	Expired   Outcome = "expired"    // a Pix out of time
	Disputed  Outcome = "needs_response"
	Won       Outcome = "won"
	Lost      Outcome = "lost"
)

type payment struct {
	ID, Account, Method, Intent string
	ReturnURL                   string
	AmountCents, FeeCents       int64
	Status                      string
	Refusal                     Outcome // why a card was refused
	Dispute                     string
	Refunds                     []refund
	Created, Paid, Expires      time.Time
	reads                       int // since it was paid
}

type refund struct {
	ID                    string
	AmountCents, FeeCents int64
	Status                string // a Pix's is pending for some seconds
}

func (p *payment) apply(o Outcome, now time.Time) {
	switch o {
	case Approved:
		p.Status, p.Paid, p.Refusal = "succeeded", now, ""
	case Pending, NeedsBank:
		p.Status = "requires_action"
	case Expired:
		p.Status = "requires_payment_method"
	case Disputed, Won, Lost:
		p.Dispute = string(o)
	default:
		p.Status, p.Refusal = "requires_payment_method", o
	}
}

func (p *payment) refunded() (total int64) {
	for _, r := range p.Refunds {
		if r.Status != "failed" {
			total += r.AmountCents
		}
	}
	return total
}

func (p *payment) feeRefunded() (total int64) {
	for _, r := range p.Refunds {
		if r.Status != "failed" {
			total += r.FeeCents
		}
	}
	return total
}

// body is the payment as the API shows it. A read has its charge in it.
func (p *payment) body(expanded bool) map[string]any {
	b := realAnswer("payment_intent")
	b["id"], b["amount"], b["status"], b["created"] = p.ID, p.AmountCents, p.Status, p.Created.Unix()
	b["application_fee_amount"], b["metadata"] = p.FeeCents, map[string]any{"intent_id": p.Intent}
	b["payment_method_types"], b["next_action"], b["last_payment_error"] = []any{p.Method}, nil, nil
	b["amount_received"], b["latest_charge"] = 0, nil
	switch {
	case p.Status == "requires_action" && p.Method == "pix":
		b["next_action"] = map[string]any{"type": "pix_display_qr_code", "pix_display_qr_code": map[string]any{
			"data": "00020126fake" + p.ID, "expires_at": p.Expires.Unix(),
			"hosted_instructions_url": "https://payments.stripe.test/pix/instructions/" + p.ID, "image_url_png": "https://qr.stripe.test/" + p.ID + ".png",
		}}
	case p.Status == "requires_action":
		b["next_action"] = map[string]any{"type": "redirect_to_url", "redirect_to_url": map[string]any{
			"return_url": p.ReturnURL, "url": "https://hooks.stripe.test/3d_secure_2/" + p.ID,
		}}
	case p.Refusal != "":
		b["last_payment_error"] = p.errorBody()
	case p.Status == "requires_payment_method":
		b["last_payment_error"] = map[string]any{"code": "payment_intent_payment_attempt_failed", "message": "The payment failed.", "type": "card_error"}
	}
	if !p.Paid.IsZero() {
		b["amount_received"] = p.AmountCents
		b["latest_charge"] = p.chargeID()
		if expanded {
			p.reads++
			// The cut and the fees of a Pix show up a few seconds after it's
			// paid.
			b["latest_charge"] = p.chargeBody(p.Method != "pix" || p.reads > 1)
		}
	}
	return b
}

func (p *payment) chargeID() string { return "ch_" + p.ID }

func (p *payment) chargeBody(withFees bool) map[string]any {
	b := realAnswer("charge")
	refunds := make([]any, 0, len(p.Refunds))
	for _, r := range p.Refunds {
		refunds = append(refunds, p.refundBody(r))
	}
	b["id"], b["payment_intent"], b["amount"], b["amount_refunded"] = p.chargeID(), p.ID, p.AmountCents, p.refunded()
	b["created"], b["refunded"], b["disputed"] = p.Paid.Unix(), p.refunded() == p.AmountCents, p.Dispute != ""
	b["refunds"] = map[string]any{"object": "list", "data": refunds, "has_more": false}
	b["metadata"], b["application_fee_amount"] = map[string]any{"intent_id": p.Intent}, p.FeeCents
	b["application_fee"], b["balance_transaction"] = nil, nil
	if withFees {
		stripeFee := (p.AmountCents*399+5000)/10000 + 39
		if p.Method == "pix" {
			stripeFee = (p.AmountCents*119 + 5000) / 10000
		}
		if p.FeeCents > 0 {
			b["application_fee"] = map[string]any{"id": "fee_" + p.ID, "amount": p.FeeCents, "amount_refunded": p.feeRefunded()}
		}
		b["balance_transaction"] = map[string]any{
			"id": "txn_" + p.ID, "amount": p.AmountCents, "fee": stripeFee + p.FeeCents, "net": p.AmountCents - stripeFee - p.FeeCents,
			"available_on": p.Paid.AddDate(0, 0, 30).Unix(),
			"fee_details": []any{
				map[string]any{"type": "stripe_fee", "amount": stripeFee}, map[string]any{"type": "application_fee", "amount": p.FeeCents},
			},
		}
	}
	return b
}

func (p *payment) refundBody(r refund) map[string]any {
	b := realAnswer("refund")
	b["id"], b["amount"], b["payment_intent"], b["charge"], b["status"] = r.ID, r.AmountCents, p.ID, p.chargeID(), r.Status
	return b
}

func (p *payment) disputeBody() map[string]any {
	b := realAnswer("dispute")
	b["id"], b["amount"], b["payment_intent"], b["charge"], b["status"] = "du_"+p.ID, p.AmountCents, p.ID, p.chargeID(), p.Dispute
	return b
}

// errorBody is why a card was refused. Stripe says it in decline_code.
func (p *payment) errorBody() map[string]any {
	code := string(p.Refusal)
	if p.Refusal == Declined || p.Refusal == NoMoney || p.Refusal == HighRisk {
		code = "card_declined"
	}
	return map[string]any{"code": code, "decline_code": string(p.Refusal), "message": "Your card was declined.", "type": "card_error"}
}

func (p *payment) refusalBody() map[string]any {
	b := p.errorBody()
	b["payment_intent"] = p.body(false)
	return b
}

func realAnswer(name string) (body map[string]any) {
	raw, err := answers.ReadFile("answers/" + name + ".json")
	if err == nil {
		err = json.Unmarshal(raw, &body)
	}
	if err != nil {
		panic(fmt.Errorf("answer %s: %w", name, err)) // embedded, so a wrong name is a bug here
	}
	return body
}
