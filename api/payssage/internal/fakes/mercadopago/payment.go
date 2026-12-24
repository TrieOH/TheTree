package mercadopago

import (
	"embed"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"time"
)

//go:embed answers/*.json
var answers embed.FS

const (
	pix        = "pix"
	timeLayout = "2006-01-02T15:04:05.000-07:00"

	cardFeeBps = 399 // what a real R$ 1.00 card and Pix cost the seller
	pixFeeBps  = 99
)

type payment struct {
	ID          int64
	Seller      int64
	App         string // the client ID it was made through
	Page        string // the unguessable part of its page's address
	Method      string
	Reference   string
	AmountCents int64
	FeeCents    int64 // our cut
	Status      string
	Detail      string
	Created     time.Time
	Approved    time.Time
	Expires     string
	Refunds     []refund
	Dispute     int64 // its ID, once there is one
}

type refund struct {
	ID          int64
	AmountCents int64
	FeeCents    int64 // the part of our cut that went back with it
	Created     time.Time
}

func (p *payment) apply(o Outcome, now time.Time) {
	p.Status, p.Detail = outcomes[o][0], outcomes[o][1]
	if p.Status == "approved" {
		p.Approved = now
	}
}

func (p *payment) refunded() (total int64) {
	for _, f := range p.Refunds {
		total += f.AmountCents
	}
	return total
}

func (p *payment) feeRefunded() (total int64) {
	for _, f := range p.Refunds {
		total += f.FeeCents
	}
	return total
}

// addRefund returns our cut in proportion, as production does.
func (p *payment) addRefund(id, amount int64, now time.Time) refund {
	feeAfter := int64(math.Round(float64(p.FeeCents) * float64(p.refunded()+amount) / float64(p.AmountCents)))
	f := refund{ID: id, AmountCents: amount, FeeCents: feeAfter - p.feeRefunded(), Created: now}
	p.Refunds = append(p.Refunds, f)
	p.Detail = "partially_refunded"
	if p.refunded() == p.AmountCents {
		p.Status, p.Detail = "refunded", "refunded"
	}
	return f
}

// body is the payment as the API shows it: a real answer with this payment's
// values in it.
func (p *payment) body() map[string]any {
	b := realAnswer("card")
	mpFee := (p.AmountCents*cardFeeBps + 5000) / 10000
	if p.Method == pix {
		b = realAnswer(pix)
		mpFee = (p.AmountCents*pixFeeBps + 5000) / 10000
	}
	b["id"], b["collector_id"], b["external_reference"] = p.ID, p.Seller, p.Reference
	b["payment_method_id"], b["live_mode"] = p.Method, true
	b["status"], b["status_detail"] = p.Status, p.Detail
	b["transaction_amount"], b["transaction_amount_refunded"] = reais(p.AmountCents), reais(p.refunded())
	b["date_created"], b["date_approved"], b["date_of_expiration"] = date(p.Created), nil, nil
	b["money_release_date"], b["fee_details"], b["charges_details"] = nil, []any{}, []any{}
	if p.Expires != "" {
		b["date_of_expiration"] = p.Expires
	}
	net := int64(0)
	if !p.Approved.IsZero() {
		net = p.AmountCents - mpFee - p.FeeCents
		b["date_approved"], b["money_release_date"] = date(p.Approved), date(p.Approved)
		charges := []any{p.charge("mercadopago_fee", "mp", mpFee, 0)}
		fees := []any{map[string]any{"type": "mercadopago_fee", "amount": reais(mpFee), "fee_payer": "collector"}}
		if p.FeeCents > 0 {
			// Still the whole cut after a refund: charges_details is the one to trust.
			fees = append(fees, map[string]any{"type": "application_fee", "amount": reais(p.FeeCents), "fee_payer": "collector"})
			charges = append(charges, p.charge("third_payment", "marketplace_owner", p.FeeCents, p.feeRefunded()))
		}
		b["fee_details"], b["charges_details"] = fees, charges
	}
	b["transaction_details"] = map[string]any{"net_received_amount": reais(net), "total_paid_amount": reais(p.AmountCents)}
	refunds := make([]any, 0, len(p.Refunds))
	for _, f := range p.Refunds {
		refunds = append(refunds, p.refundBody(f))
	}
	b["refunds"] = refunds
	return b
}

func (p *payment) charge(name, to string, original, refunded int64) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(p.ID, 10) + "-" + name, "name": name, "type": "fee",
		"accounts": map[string]any{"from": "collector", "to": to},
		"amounts":  map[string]any{"original": reais(original), "refunded": reais(refunded)},
	}
}

func (p *payment) refundBody(f refund) map[string]any {
	b := realAnswer("refund")
	b["id"], b["payment_id"], b["amount"], b["date_created"] = f.ID, p.ID, reais(f.AmountCents), date(f.Created)
	b["amount_refunded_to_payer"] = reais(f.AmountCents)
	b["charges_details"] = []any{map[string]any{
		"id": strconv.FormatInt(p.ID, 10) + "-third_payment", "amount": reais(f.FeeCents),
	}}
	return b
}

func realAnswer(name string) (body map[string]any) {
	raw, err := answers.ReadFile("answers/" + name + ".json")
	if err == nil {
		err = json.Unmarshal(raw, &body)
	}
	if err != nil {
		panic(err) // embedded, so a wrong name is a bug here
	}
	return body
}

// problem is MercadoPago's error shape. Some errors have no cause.
func problem(status int, message string, code int) answer {
	kind := map[int]string{http.StatusBadRequest: "bad_request", http.StatusNotFound: "not_found", http.StatusTooManyRequests: "too_many_requests"}[status]
	causes := []any{}
	if code != 0 {
		causes = append(causes, map[string]any{"code": code, "description": message})
	}
	return answer{status, map[string]any{"message": message, "error": kind, "status": status, "cause": causes}}
}

func reais(cents int64) float64 { return float64(cents) / 100 }

func cents(v any) int64 {
	n, _ := v.(float64)
	return int64(math.Round(n * 100))
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

func date(t time.Time) string { return t.In(time.FixedZone("", -4*60*60)).Format(timeLayout) }

// validCPF checks the two check digits: production refuses a CPF that can't
// exist.
func validCPF(cpf string) bool {
	if len(cpf) != 11 {
		return false
	}
	for n := 9; n < 11; n++ {
		sum := 0
		for i := range n {
			sum += int(cpf[i]-'0') * (n + 1 - i)
		}
		if sum*10%11%10 != int(cpf[n]-'0') {
			return false
		}
	}
	return true
}
