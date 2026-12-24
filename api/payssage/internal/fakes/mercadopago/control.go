package mercadopago

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"
	"uuid"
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
	// Not recorded: MercadoPago's test side can't cause a dispute. These are
	// from its docs, and easy to change here.
	Disputed:  {"charged_back", "in_process"},
	Won:       {"charged_back", "reimbursed"},
	Lost:      {"charged_back", "settled"},
	Challenge: {"pending", "pending_challenge"},
}

// Operation is a call that can be made to fail.
type Operation string

const (
	OpToken      Operation = "token"
	OpCreate     Operation = "create"
	OpRead       Operation = "read"
	OpSearch     Operation = "search"
	OpCancel     Operation = "cancel"
	OpRefund     Operation = "refund"
	OpDisconnect Operation = "disconnect"
)

// Failure is an error answer. AfterDoing makes it an error for something that
// did happen, as two real refunds did. Drop closes the connection without an
// answer, like a timeout.
type Failure struct {
	Status     int
	Message    string
	AfterDoing bool
	Drop       bool
}

// Next sets how the next payments are answered, one each.
func (s *Server) Next(o ...Outcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = append(s.next, o...)
}

func (s *Server) takeOutcome() Outcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.next) == 0 {
		return ""
	}
	o := s.next[0]
	s.next = s.next[1:]
	return o
}

// Fail makes the next calls of op fail, one per failure.
func (s *Server) Fail(op Operation, f ...Failure) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[op] = append(s.failures[op], f...)
}

func (s *Server) takeFailure(op Operation) (Failure, bool) {
	if len(s.failures[op]) == 0 {
		return Failure{}, false
	}
	f := s.failures[op][0]
	s.failures[op] = s.failures[op][1:]
	return f, true
}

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
		s.notify(a, p, "payment.updated")
		return nil
	})
}

// Requests are the calls received so far for a method and path, in order.
func (s *Server) Requests(method, path string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.requests), func(r Request) bool { return r.Method != method || r.Path != path })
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

// Webhook is a signed message, ready to send. It only has the payment's ID,
// as the real ones do.
type Webhook struct {
	URL    string
	Header http.Header
	Body   []byte
}

func (s *Server) notify(a *Account, p *payment, action string) {
	s.sign(a, s.appNamed(p.App), "payment", action, strconv.FormatInt(p.ID, 10), p.Seller)
}

func (s *Server) sign(a *Account, app App, kind, action, id string, seller int64) {
	requestID, ts := uuid.New().String(), strconv.FormatInt(s.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(app.WebhookSecret))
	_, _ = fmt.Fprintf(mac, "id:%s;request-id:%s;ts:%s;", id, requestID, ts)
	body, _ := json.Marshal(map[string]any{
		"action": action, "api_version": "v1", "type": kind, "live_mode": true, "id": newID(),
		"data": map[string]any{"id": id}, "date_created": s.Now().UTC(), "user_id": strconv.FormatInt(seller, 10),
	})
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	header.Set("X-Request-Id", requestID)
	header.Set("X-Signature", "ts="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
	a.hooks = append(a.hooks, Webhook{URL: app.WebhookURL + "?data.id=" + id + "&type=" + kind, Header: header, Body: body})
}

// post sends a webhook on its own, like MercadoPago: Payssage's answer to the
// call that caused it doesn't wait for it.
func post(h Webhook) {
	go func() {
		time.Sleep(200 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = h.Send(ctx, http.DefaultClient)
	}()
}

// Send posts the webhook.
func (h Webhook) Send(ctx context.Context, client *http.Client) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(h.Body))
	if err != nil {
		return err
	}
	req.Header = h.Header
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	return res.Body.Close()
}
