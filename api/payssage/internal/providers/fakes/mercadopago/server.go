// Package mercadopago is a fake MercadoPago: an HTTP server that answers like
// the real API, so Payssage's own provider code runs against it from end to
// end. Its answers are copied from real ones (answers/), and where test mode
// and production differ it follows production.
package mercadopago

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"payssage/internal/providers/fakes/script"
)

// App is the MercadoPago app that sellers connect to.
type App struct {
	ClientID      string
	ClientSecret  string
	RedirectURI   string // where a seller goes back to, and nowhere else
	WebhookURL    string
	PublicURL     string // where a browser finds the pages
	WebhookSecret string
}

type Server struct {
	script.Script[Outcome]

	// OnWebhook sends a webhook. A test replaces it to send them late,
	// twice, out of order or never.
	OnWebhook func(script.Webhook)
	// Now is the clock, for tests about deadlines.
	Now func() time.Time
	// ShortDisputes leaves the payment out of a dispute's webhook, as
	// MercadoPago's simulator does.
	ShortDisputes bool

	mux    *http.ServeMux
	app    App            // the one it was made with
	apps   map[string]App // every one, by client ID
	store  Store
	online bool

	mu     sync.Mutex
	owners map[int64]int64 // payment to seller, for a test to name one by its ID
}

// New is the fake for tests and test mode: it remembers in memory, does what
// a test says, and takes any made-up data.
func New(app App) *Server { return newServer(app, &Memory{}, false) }

// NewOnline is the fake that sandbox wallets use, on any server. Nothing can
// be scripted: outcomes are picked on its pages. It takes only made-up cards
// and people, so nobody types real ones.
func NewOnline(app App, store Store) *Server { return newServer(app, store, true) }

func newServer(app App, store Store, online bool) *Server {
	s := &Server{
		OnWebhook: script.Post, Now: time.Now, app: app, apps: map[string]App{app.ClientID: app}, store: store, online: online, mux: http.NewServeMux(),
		owners: map[int64]int64{},
	}
	s.mux.HandleFunc("GET /authorization", s.consentPage)
	s.mux.HandleFunc("GET /authorization/answer", s.consentAnswer)
	s.mux.HandleFunc("GET /pay/{seller}/{page}", s.payPage)
	s.mux.HandleFunc("POST /pay/{seller}/{page}", s.payAnswer)
	s.mux.HandleFunc("POST /oauth/token", s.recorded(OpToken, s.tokenSeller, s.token))
	s.mux.HandleFunc("POST /v1/card_tokens", s.cardToken)
	s.mux.HandleFunc("POST /v1/payments", s.recorded(OpCreate, bearerSeller, s.create))
	s.mux.HandleFunc("GET /v1/payments/search", s.recorded(OpSearch, bearerSeller, s.search))
	s.mux.HandleFunc("GET /v1/payments/{id}", s.recorded(OpRead, bearerSeller, s.read))
	s.mux.HandleFunc("PUT /v1/payments/{id}", s.recorded(OpCancel, bearerSeller, s.cancel))
	s.mux.HandleFunc("POST /v1/payments/{id}/refunds", s.recorded(OpRefund, bearerSeller, s.refund))
	s.mux.HandleFunc("GET /v1/chargebacks/{id}", s.recorded(OpRead, bearerSeller, s.chargeback))
	s.mux.HandleFunc("DELETE /users/{user}/applications/{app}", s.recorded(OpDisconnect, bearerSeller, s.disconnected))
	if !online {
		s.mux.HandleFunc("POST /_fake/next", s.controlNext)
		s.mux.HandleFunc("POST /_fake/payments/{id}", s.controlPayment)
	}
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// answer is a status and a JSON body.
type answer struct {
	status int
	body   any
}

type handler func(a *Account, r *http.Request, body map[string]any) answer

// AddApp adds another client's app.
func (s *Server) AddApp(app App) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apps[app.ClientID] = app
}

func (s *Server) appNamed(clientID string) App {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.apps[clientID]
}

// update runs fn on a seller's account, and sends the webhooks it caused once
// it's saved.
func (s *Server) update(ctx context.Context, seller int64, fn func(*Account) error) error {
	var hooks []script.Webhook
	err := s.store.Update(ctx, seller, func(a *Account) error {
		a.init()
		a.hooks = nil
		err := fn(a)
		hooks = a.hooks
		return err
	})
	if err != nil {
		return err
	}
	for _, h := range hooks {
		s.OnWebhook(h)
	}
	return nil
}

// recorded finds the request's seller, runs the handler on their account, and
// applies the failure a test asked for.
func (s *Server) recorded(op script.Operation, sellerOf func(*http.Request, map[string]any) int64, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		fail, failing := s.record(op, r, body)

		var out answer
		if !failing || fail.AfterDoing {
			seller := sellerOf(r, body)
			out = unauthorized
			err := s.update(r.Context(), seller, func(a *Account) error {
				if op == OpToken || (a.app(bearer(r)) != "") {
					out = h(a, r, body)
				}
				return nil
			})
			if err != nil {
				out = problem(http.StatusInternalServerError, "internal_error", 0)
			}
		}
		switch {
		case failing && fail.Drop:
			panic(http.ErrAbortHandler) // closes the connection without an answer
		case failing:
			out = problem(fail.Status, fail.Message, 0)
		}
		out.write(w)
	}
}

func (a answer) write(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(a.status)
	_ = json.NewEncoder(w).Encode(a.body)
}

// record keeps a request for a test to look at, and takes the failure it
// asked for.
func (s *Server) record(op script.Operation, r *http.Request, body map[string]any) (script.Failure, bool) {
	if s.online {
		return script.Failure{}, false
	}
	return s.Record(op, r, body)
}

func (s *Server) create(a *Account, r *http.Request, body map[string]any) answer {
	key := r.Header.Get("X-Idempotency-Key")
	if id, done := a.Keys[key]; done && key != "" {
		return answer{http.StatusCreated, s.body(a.Payments[id])}
	}
	payer, _ := body["payer"].(map[string]any)
	doc, _ := payer["identification"].(map[string]any)
	if doc["type"] == "CPF" && !validCPF(text(doc["number"])) {
		return problem(http.StatusBadRequest, "Invalid user identification number", 2067)
	}
	if s.online && !madeUpPerson(text(payer["email"]), text(doc["number"])) {
		return problem(http.StatusBadRequest, "sandbox: use a made-up person, with an email at example.com and CPF 12345678909", 0)
	}

	p := &payment{
		Seller: bearerSeller(r, nil), Page: uuid.New().String(), App: a.app(bearer(r)), Method: text(body["payment_method_id"]), Reference: text(body["external_reference"]),
		AmountCents: cents(body["transaction_amount"]), FeeCents: cents(body["application_fee"]), Created: s.Now(),
	}
	outcome := s.TakeOutcome()
	if p.Method == pix {
		p.Expires = text(body["date_of_expiration"])
		if outcome == "" {
			outcome = Pending
		}
	} else {
		card := text(body["token"])
		if card == "" || a.Used[card] {
			return problem(http.StatusBadRequest, "Invalid card_token_id", 3003)
		}
		a.Used[card] = true
		if s.online {
			// Without a scripted card, the answer is picked on the page.
			outcome = cmp.Or(tokenOutcome(card), InReview)
		}
		outcome = cmp.Or(outcome, Approved)
	}
	p.ID = newID()
	p.apply(outcome, s.Now())
	a.Payments[p.ID] = p
	a.Keys[key] = p.ID
	if !s.online {
		s.mu.Lock()
		s.owners[p.ID] = p.Seller
		s.mu.Unlock()
	}
	s.notify(a, p, "payment.created")
	return answer{http.StatusCreated, s.body(p)}
}

func (s *Server) read(a *Account, r *http.Request, _ map[string]any) answer {
	p, denied := a.payment(r)
	if denied != nil {
		return *denied
	}
	return answer{http.StatusOK, s.body(p)}
}

func (s *Server) search(a *Account, r *http.Request, _ map[string]any) answer {
	results := []any{}
	for _, p := range a.Payments {
		if p.Reference == r.URL.Query().Get("external_reference") {
			results = append(results, s.body(p))
		}
	}
	return answer{http.StatusOK, map[string]any{
		"results": results, "paging": map[string]any{"total": len(results), "offset": 0, "limit": 30},
	}}
}

func (s *Server) cancel(a *Account, r *http.Request, _ map[string]any) answer {
	p, denied := a.payment(r)
	if denied != nil {
		return *denied
	}
	switch p.Status {
	case "pending", "in_process":
		p.Status, p.Detail = "cancelled", "by_collector"
		s.notify(a, p, "payment.updated")
	case "cancelled":
	default:
		return problem(http.StatusBadRequest, "The action requested is not valid for the current payment state", 2018)
	}
	return answer{http.StatusOK, s.body(p)}
}

func (s *Server) refund(a *Account, r *http.Request, body map[string]any) answer {
	p, denied := a.payment(r)
	if denied != nil {
		return *denied
	}
	key := r.Header.Get("X-Idempotency-Key")
	if id, done := a.Keys[key]; done {
		i := slices.IndexFunc(p.Refunds, func(f refund) bool { return f.ID == id })
		return answer{http.StatusCreated, p.refundBody(p.Refunds[i])}
	}
	left := p.AmountCents - p.refunded()
	if p.Status != "approved" || left == 0 {
		return problem(http.StatusBadRequest, "The action requested is not valid for the current payment state", 2063)
	}
	amount := left
	if _, partial := body["amount"]; partial {
		amount = cents(body["amount"])
	}
	if amount <= 0 || amount > left {
		return problem(http.StatusBadRequest, "Invalid transaction_amount for update", 2017)
	}
	f := p.addRefund(newID(), amount, s.Now())
	a.Keys[key] = f.ID
	s.notify(a, p, "payment.updated")
	return answer{http.StatusCreated, p.refundBody(f)}
}

// chargeback is a dispute, which lists its payments.
func (s *Server) chargeback(a *Account, r *http.Request, _ map[string]any) answer {
	for _, p := range a.Payments {
		if p.Dispute != 0 && strconv.FormatInt(p.Dispute, 10) == r.PathValue("id") && p.App == a.app(bearer(r)) {
			return answer{http.StatusOK, map[string]any{"id": p.Dispute, "payments": []int64{p.ID}, "amount": reais(p.AmountCents)}}
		}
	}
	return problem(http.StatusNotFound, "Chargeback not found", 0)
}

// newID follows the clock, so IDs from different accounts and different
// processes don't meet. It fits in a JSON number.
func newID() int64 { return time.Now().UnixMicro()*4 + int64(idTail.Add(1)%4) }

var idTail atomic.Uint32

// payment finds the request's payment.
func (a *Account) payment(r *http.Request) (*payment, *answer) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p := a.Payments[id]
	if p == nil || p.App != a.app(bearer(r)) {
		return nil, new(problem(http.StatusNotFound, "Payment not found", 2000))
	}
	return p, nil
}

// body is the payment with the address of its page, where the real API has
// the buyer's.
func (s *Server) body(p *payment) map[string]any {
	b := p.body()
	page := fmt.Sprintf("%s/pay/%d/%s", s.app.PublicURL, p.Seller, p.Page)
	if p.Method == pix {
		b["point_of_interaction"].(map[string]any)["transaction_data"].(map[string]any)["ticket_url"] = page
	} else {
		b["transaction_details"].(map[string]any)["external_resource_url"] = page
		if p.Detail == outcomes[Challenge][1] {
			b["three_ds_info"] = map[string]any{"external_resource_url": page, "creq": "made-up"}
		}
	}
	return b
}
