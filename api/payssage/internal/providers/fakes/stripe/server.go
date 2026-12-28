// Package stripe is a fake Stripe, with the parts of its API that Payssage
// uses: a platform whose sellers have full Stripe accounts and are charged
// directly. Its answers are copied from recorded ones (answers/). Sandbox
// wallets don't use it: they use Stripe's own test mode.
package stripe

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"payssage/internal/providers/fakes/script"
)

// App is a platform on Stripe.
type App struct {
	SecretKey     string
	ClientID      string // ca_...
	WebhookURL    string
	WebhookSecret string
}

// The calls that can be made to fail.
const (
	OpAccount    script.Operation = "account"
	OpCreate     script.Operation = "create"
	OpRead       script.Operation = "read"
	OpSearch     script.Operation = "search"
	OpCancel     script.Operation = "cancel"
	OpRefund     script.Operation = "refund"
	OpDisputes   script.Operation = "disputes"
	OpDisconnect script.Operation = "disconnect"
)

type Server struct {
	script.Script[Outcome]

	// OnWebhook sends a webhook. A test replaces it to send them late,
	// twice, out of order or never. It runs with the state locked, so it must
	// not call the server back.
	OnWebhook func(script.Webhook)
	Now       func() time.Time

	mux      *http.ServeMux
	url      string // where a browser finds the sign-up page
	mu       sync.Mutex
	apps     map[string]App // by secret key
	lastID   int
	accounts map[string]*account
	payments map[string]*payment
	replies  map[string]answer // by idempotency key
	links    map[string]link   // sign-up pages
}

func New(url string, apps ...App) *Server {
	s := &Server{
		OnWebhook: script.Post, Now: time.Now, url: url, mux: http.NewServeMux(), apps: map[string]App{}, accounts: map[string]*account{},
		payments: map[string]*payment{}, replies: map[string]answer{}, links: map[string]link{},
	}
	for _, app := range apps {
		s.AddApp(app)
	}
	s.mux.HandleFunc("GET /v1/account", s.platform(OpAccount, func(app App, _ form) answer {
		return answer{http.StatusOK, map[string]any{"id": "acct_platform_" + app.ClientID, "object": "account"}}
	}))
	s.mux.HandleFunc("POST /v1/accounts", s.platform(OpAccount, s.createAccount))
	s.mux.HandleFunc("GET /v1/accounts/{id}", s.platform(OpAccount, s.readAccount))
	s.mux.HandleFunc("POST /v1/account_links", s.platform(OpAccount, s.createLink))
	s.mux.HandleFunc("GET /setup/{link}", s.signUp)
	s.mux.HandleFunc("POST /oauth/deauthorize", s.platform(OpDisconnect, s.deauthorize))
	s.mux.HandleFunc("POST /v1/payment_intents", s.seller(OpCreate, s.create))
	s.mux.HandleFunc("GET /v1/payment_intents/search", s.seller(OpSearch, s.search))
	s.mux.HandleFunc("GET /v1/payment_intents/{id}", s.seller(OpRead, s.read))
	s.mux.HandleFunc("POST /v1/payment_intents/{id}/cancel", s.seller(OpCancel, s.cancel))
	s.mux.HandleFunc("POST /v1/refunds", s.seller(OpRefund, s.refund))
	s.mux.HandleFunc("GET /v1/refunds/{id}", s.seller(OpRead, s.readRefund))
	s.mux.HandleFunc("GET /v1/disputes", s.seller(OpDisputes, s.disputes))
	s.mux.HandleFunc("POST /_fake/apps", s.controlApp)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) AddApp(app App) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apps[app.SecretKey] = app
}

type answer struct {
	status int
	body   any
}

// form is a request's parameters: Stripe takes them as a form, in the body or
// the address.
type form struct {
	*http.Request
}

func (f form) cents(name string) int64 {
	n, _ := strconv.ParseInt(f.FormValue(name), 10, 64)
	return n
}

// platform serves a call made as the platform itself. Idempotent calls get
// the first answer again.
func (s *Server) platform(op script.Operation, h func(App, form) answer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		sent := map[string]any{}
		for name, values := range r.Form {
			sent[name] = values[0]
		}
		fail, failing := s.Record(op, r, sent)
		out := problem(http.StatusUnauthorized, "", "Invalid API Key provided")

		s.mu.Lock()
		app, known := s.apps[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if known && (!failing || fail.AfterDoing) {
			key := r.Header.Get("Idempotency-Key")
			first, repeat := s.replies[key]
			if out = first; !repeat || key == "" {
				out = h(app, form{r})
				s.replies[key] = out
			}
		}
		s.mu.Unlock()

		switch {
		case failing && fail.Drop:
			panic(http.ErrAbortHandler) // closes the connection without an answer
		case failing:
			out = problem(fail.Status, "", fail.Message)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(out.status)
		_ = json.NewEncoder(w).Encode(out.body)
	}
}

// seller serves a call made on a seller's account (Stripe-Account).
func (s *Server) seller(op script.Operation, h func(*account, form) answer) http.HandlerFunc {
	return s.platform(op, func(app App, f form) answer {
		a := s.accounts[f.Header.Get("Stripe-Account")]
		if a == nil || a.App != app.SecretKey {
			return problem(http.StatusForbidden, "account_invalid", "The provided key does not have access to this account, or the account does not exist.")
		}
		return h(a, f)
	})
}

func (s *Server) create(a *account, f form) answer {
	if !a.Ready {
		return problem(http.StatusBadRequest, "", "Your account cannot currently make live charges.")
	}
	pixSeconds := f.cents("payment_method_options[pix][expires_after_seconds]")
	p := &payment{
		ID: s.newID("pi"), Account: a.ID, Method: f.FormValue("payment_method_types[0]"), AmountCents: f.cents("amount"),
		FeeCents: f.cents("application_fee_amount"), Intent: f.FormValue("metadata[intent_id]"), Created: s.Now(),
		ReturnURL: f.FormValue("return_url"),
	}
	outcome := s.TakeOutcome()
	switch {
	case p.Method != "pix" && f.FormValue("payment_method") == "":
		return problem(http.StatusBadRequest, "parameter_missing", "You must provide a payment method.")
	case p.Method == "pix" && pixSeconds != 0 && pixSeconds < 60:
		return problem(http.StatusBadRequest, "", "This value must be greater than or equal to 60.")
	case p.Method == "pix":
		p.Expires = s.Now().Add(time.Duration(pixSeconds) * time.Second)
		if outcome == "" {
			outcome = Pending
		}
	case outcome == "":
		outcome = Approved
	}
	p.apply(outcome, s.Now())
	s.payments[p.ID] = p
	s.notifyPayment(p)
	if p.Refusal != "" {
		return answer{http.StatusPaymentRequired, map[string]any{"error": p.refusalBody()}}
	}
	return answer{http.StatusOK, p.body(false)}
}

func (s *Server) read(a *account, f form) answer {
	p := s.payments[f.PathValue("id")]
	if p == nil || p.Account != a.ID {
		return problem(http.StatusNotFound, "resource_missing", "No such payment_intent: '"+f.PathValue("id")+"'")
	}
	return answer{http.StatusOK, p.body(true)}
}

// search finds a payment by our metadata. It isn't in the recordings: the
// query is from Stripe's docs.
func (s *Server) search(a *account, f form) answer {
	found := []any{}
	for _, p := range s.payments {
		if p.Account == a.ID && f.FormValue("query") == "metadata['intent_id']:'"+p.Intent+"'" {
			found = append(found, p.body(true))
		}
	}
	return answer{http.StatusOK, map[string]any{"object": "search_result", "data": found, "has_more": false}}
}

func (s *Server) cancel(a *account, f form) answer {
	p := s.payments[f.PathValue("id")]
	if p == nil || p.Account != a.ID {
		return problem(http.StatusNotFound, "resource_missing", "No such payment_intent")
	}
	if p.Status == "succeeded" || p.Status == "canceled" {
		return problem(http.StatusBadRequest, "payment_intent_unexpected_state", "You cannot cancel this PaymentIntent because it has a status of "+p.Status+".")
	}
	p.Status = "canceled"
	s.notifyPayment(p)
	return answer{http.StatusOK, p.body(false)}
}

func (s *Server) refund(a *account, f form) answer {
	p := s.payments[f.FormValue("payment_intent")]
	if p == nil || p.Account != a.ID || p.Status != "succeeded" {
		return problem(http.StatusBadRequest, "", "This PaymentIntent does not have a successful charge to refund.")
	}
	left := p.AmountCents - p.refunded()
	amount := left
	if f.FormValue("amount") != "" {
		amount = f.cents("amount")
	}
	switch {
	case left == 0:
		return problem(http.StatusBadRequest, "charge_already_refunded", "Charge has already been refunded.")
	case amount > left || amount <= 0:
		return problem(http.StatusBadRequest, "", "Refund amount is greater than unrefunded amount on charge")
	}
	done := refund{ID: s.newID("re"), AmountCents: amount, Status: "succeeded"}
	if p.Method == "pix" {
		done.Status = "pending" // until EndRefunds
	}
	if f.FormValue("refund_application_fee") == "true" {
		done.FeeCents = p.FeeCents * amount / p.AmountCents
		if amount == left {
			done.FeeCents = p.FeeCents - p.feeRefunded()
		}
	}
	p.Refunds = append(p.Refunds, done)
	s.notify(p.Account, "charge.refunded", p.chargeBody(true))
	return answer{http.StatusOK, p.refundBody(done)}
}

func (s *Server) readRefund(a *account, f form) answer {
	for _, p := range s.payments {
		for _, r := range p.Refunds {
			if p.Account == a.ID && r.ID == f.PathValue("id") {
				return answer{http.StatusOK, p.refundBody(r)}
			}
		}
	}
	return problem(http.StatusNotFound, "resource_missing", "No such refund")
}

// EndRefunds finishes a Pix's pending refunds, as Stripe does some seconds
// later: "succeeded" or "failed". It says so in two webhooks.
func (s *Server) EndRefunds(paymentID, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.payments[paymentID]
	for i := range p.Refunds {
		if p.Refunds[i].Status == "pending" {
			p.Refunds[i].Status = status
			s.notify(p.Account, "refund.updated", p.refundBody(p.Refunds[i]))
			s.notify(p.Account, "charge.refund.updated", p.refundBody(p.Refunds[i]))
		}
	}
}

func (s *Server) disputes(a *account, f form) answer {
	list := []any{}
	p := s.payments[f.FormValue("payment_intent")]
	if p != nil && p.Account == a.ID && p.Dispute != "" {
		list = append(list, p.disputeBody())
	}
	return answer{http.StatusOK, map[string]any{"object": "list", "data": list, "has_more": false, "url": "/v1/disputes"}}
}

func (s *Server) newID(kind string) string {
	s.lastID++
	return kind + "_fake" + strconv.Itoa(s.lastID)
}

// problem is Stripe's error shape. Some errors have no code.
func problem(status int, code, message string) answer {
	body := map[string]any{"message": message, "type": "invalid_request_error"}
	if status >= http.StatusInternalServerError {
		body["type"] = "api_error"
	}
	if code != "" {
		body["code"] = code
	}
	return answer{status, map[string]any{"error": body}}
}

// Payments are the IDs of an account's payments, newest first.
func (s *Server) Payments(accountID string) (ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.payments {
		if p.Account == accountID {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int { return s.payments[b].Created.Compare(s.payments[a].Created) })
	return ids
}
