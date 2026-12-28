package mercadopago

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"uuid"

	"payssage/internal/providers/fakes/script"
)

// Outcome is what happens to a payment.
type Outcome string

const (
	Approved  Outcome = "approved" // a card approved, or a Pix paid
	Pending   Outcome = "pending"
	InReview  Outcome = "in_review"
	Declined  Outcome = "declined"
	NoMoney   Outcome = "no_money"
	HighRisk  Outcome = "high_risk"
	WrongCode Outcome = "wrong_code"
	Expired   Outcome = "expired"
	Disputed  Outcome = "disputed"
	Won       Outcome = "dispute_won"
	Lost      Outcome = "dispute_lost"
	Challenge Outcome = "challenge" // the buyer's bank wants them to confirm
)

var outcomes = map[Outcome][2]string{
	Approved: {"approved", "accredited"},
	Pending:  {"pending", "pending_waiting_transfer"},
	InReview: {"in_process", "pending_review_manual"},
	Declined: {"rejected", "cc_rejected_other_reason"},
	NoMoney:  {"rejected", "cc_rejected_insufficient_amount"},
	HighRisk: {"rejected", "cc_rejected_high_risk"},
	// Production answered "high risk" to a wrong security code.
	WrongCode: {"rejected", "cc_rejected_high_risk"},
	Expired:   {"cancelled", "expired"},
	// Not recorded: MercadoPago's test side can't cause a dispute. These, and
	// the dispute's own webhook, are from its docs, and easy to change here.
	Disputed:  {"charged_back", "in_process"},
	Won:       {"charged_back", "reimbursed"},
	Lost:      {"charged_back", "settled"},
	Challenge: {"pending", "pending_challenge"},
}

// The calls that can be made to fail.
const (
	OpToken      script.Operation = "token"
	OpCreate     script.Operation = "create"
	OpRead       script.Operation = "read"
	OpSearch     script.Operation = "search"
	OpCancel     script.Operation = "cancel"
	OpRefund     script.Operation = "refund"
	OpDisconnect script.Operation = "disconnect"
)

// Set gives one payment its outcome and sends the webhook. A Pix paid late is
// this, with the clock past the deadline.
func (s *Server) Set(id int64, o Outcome) error {
	s.mu.Lock()
	seller := s.owners[id]
	s.mu.Unlock()
	return s.update(context.Background(), seller, func(a *Account) error {
		p := a.Payments[id]
		if p == nil || outcomes[o][0] == "" {
			return fmt.Errorf("no payment %d or no outcome %q", id, o)
		}
		p.apply(o, s.Now())
		if p.Status == "charged_back" {
			p.Dispute = cmp.Or(p.Dispute, newID())
			data := map[string]any{"id": p.Dispute, "payment_id": p.ID}
			if s.ShortDisputes {
				delete(data, "payment_id")
			}
			s.sign(a, s.appNamed(p.App), "topic_chargebacks_wh", "updated", strconv.FormatInt(p.Dispute, 10), data, p.Seller)
		}
		s.notify(a, p, "payment.updated")
		return nil
	})
}

func (s *Server) controlNext(w http.ResponseWriter, r *http.Request) {
	var in struct{ Outcome Outcome }
	err := json.NewDecoder(r.Body).Decode(&in)
	if err != nil || outcomes[in.Outcome][0] == "" {
		http.Error(w, "unknown outcome", http.StatusBadRequest)
		return
	}
	s.Next(in.Outcome)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) controlPayment(w http.ResponseWriter, r *http.Request) {
	var in struct{ Outcome Outcome }
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	err := json.NewDecoder(r.Body).Decode(&in)
	if err == nil {
		err = s.Set(id, in.Outcome)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) notify(a *Account, p *payment, action string) {
	id := strconv.FormatInt(p.ID, 10)
	s.sign(a, s.appNamed(p.App), "payment", action, id, map[string]any{"id": id}, p.Seller)
}

func (s *Server) sign(a *Account, app App, kind, action, id string, data map[string]any, seller int64) {
	requestID, ts := uuid.New().String(), strconv.FormatInt(s.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(app.WebhookSecret))
	_, _ = fmt.Fprintf(mac, "id:%s;request-id:%s;ts:%s;", id, requestID, ts)
	body, _ := json.Marshal(map[string]any{
		"action": action, "api_version": "v1", "type": kind, "live_mode": true, "id": newID(),
		"data": data, "date_created": s.Now().UTC(), "user_id": strconv.FormatInt(seller, 10),
	})
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	header.Set("X-Request-Id", requestID)
	header.Set("X-Signature", "ts="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
	a.hooks = append(a.hooks, script.Webhook{URL: app.WebhookURL + "?data.id=" + id + "&type=" + kind, Header: header, Body: body})
}
