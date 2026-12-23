// Package mercadopago is a fake MercadoPago: an HTTP server that answers like
// the real API, so Payssage's own provider code runs against it from end to
// end. Its answers are copied from real ones (answers/), and where test mode
// and production differ it follows production.
package mercadopago

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// App is the MercadoPago app that sellers connect to.
type App struct {
	ClientID      string
	ClientSecret  string
	RedirectURI   string // where a seller goes back to, and nowhere else
	WebhookURL    string
	WebhookSecret string
}

// Request is one call Payssage made, kept so a test can check what was sent.
type Request struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

type Server struct {
	// OnWebhook sends a webhook. A test replaces it to send them late,
	// twice, out of order or never. It runs with the state locked, so it must
	// not call the server back.
	OnWebhook func(Webhook)
	// Now is the clock, for tests about deadlines.
	Now func() time.Time

	mux      *http.ServeMux
	app      App
	mu       sync.Mutex
	lastID   int64
	payments map[int64]*payment
	keys     map[string]int64 // idempotency key to payment or refund ID
	cards    map[string]bool  // card tokens already used
	codes    map[string]int64 // OAuth codes to the seller that approved
	tokens   map[string]int64 // live access tokens to their seller
	refresh  map[string]string
	next     []Outcome
	failures map[Operation][]Failure
	requests []Request
}

func New(app App) *Server {
	s := &Server{
		OnWebhook: post, Now: time.Now, app: app, mux: http.NewServeMux(), lastID: 9000000100,
		payments: map[int64]*payment{}, keys: map[string]int64{}, cards: map[string]bool{},
		codes: map[string]int64{}, tokens: map[string]int64{}, refresh: map[string]string{},
		failures: map[Operation][]Failure{},
	}
	s.mux.HandleFunc("GET /authorization", s.consentPage)
	s.mux.HandleFunc("GET /authorization/answer", s.consentAnswer)
	s.mux.HandleFunc("POST /oauth/token", s.recorded(OpToken, s.token))
	s.mux.HandleFunc("POST /v1/payments", s.recorded(OpCreate, s.create))
	s.mux.HandleFunc("GET /v1/payments/search", s.recorded(OpSearch, s.search))
	s.mux.HandleFunc("GET /v1/payments/{id}", s.recorded(OpRead, s.read))
	s.mux.HandleFunc("PUT /v1/payments/{id}", s.recorded(OpCancel, s.cancel))
	s.mux.HandleFunc("POST /v1/payments/{id}/refunds", s.recorded(OpRefund, s.refund))
	s.mux.HandleFunc("POST /_fake/next", s.controlNext)
	s.mux.HandleFunc("POST /_fake/payments/{id}", s.controlPayment)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// answer is a status and a JSON body.
type answer struct {
	status int
	body   any
}

type handler func(r *http.Request, body map[string]any) answer

// recorded keeps the request and applies the failure a test asked for. The
// handler runs with the state locked.
func (s *Server) recorded(op Operation, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)

		s.mu.Lock()
		s.requests = append(s.requests, Request{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		fail, failing := s.takeFailure(op)
		var a answer
		if !failing || fail.AfterDoing {
			a = h(r, body)
		}
		s.mu.Unlock()

		switch {
		case failing && fail.Drop:
			panic(http.ErrAbortHandler) // closes the connection without an answer
		case failing:
			a = problem(fail.Status, fail.Message, 0)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_ = json.NewEncoder(w).Encode(a.body)
	}
}

func (s *Server) create(r *http.Request, body map[string]any) answer {
	seller, denied := s.seller(r)
	if denied != nil {
		return *denied
	}
	key := r.Header.Get("X-Idempotency-Key")
	if id, done := s.keys[key]; done && key != "" {
		return answer{http.StatusCreated, s.payments[id].body()}
	}
	payer, _ := body["payer"].(map[string]any)
	doc, _ := payer["identification"].(map[string]any)
	if doc["type"] == "CPF" && !validCPF(text(doc["number"])) {
		return problem(http.StatusBadRequest, "Invalid user identification number", 2067)
	}

	p := &payment{
		Seller: seller, Method: text(body["payment_method_id"]), Reference: text(body["external_reference"]),
		AmountCents: cents(body["transaction_amount"]), FeeCents: cents(body["application_fee"]), Created: s.Now(),
	}
	outcome := s.takeOutcome()
	if p.Method == pix {
		p.Expires = text(body["date_of_expiration"])
		if outcome == "" {
			outcome = Pending
		}
	} else {
		card := text(body["token"])
		if card == "" || s.cards[card] {
			return problem(http.StatusBadRequest, "Invalid card_token_id", 3003)
		}
		s.cards[card] = true
		if outcome == "" {
			outcome = Approved
		}
	}
	p.ID = s.newID()
	p.apply(outcome, s.Now())
	s.payments[p.ID] = p
	s.keys[key] = p.ID
	s.notify(p, "payment.created")
	return answer{http.StatusCreated, p.body()}
}

func (s *Server) read(r *http.Request, _ map[string]any) answer {
	p, denied := s.payment(r)
	if denied != nil {
		return *denied
	}
	return answer{http.StatusOK, p.body()}
}

func (s *Server) search(r *http.Request, _ map[string]any) answer {
	seller, denied := s.seller(r)
	if denied != nil {
		return *denied
	}
	results := []any{}
	for _, p := range s.payments {
		if p.Seller == seller && p.Reference == r.URL.Query().Get("external_reference") {
			results = append(results, p.body())
		}
	}
	return answer{http.StatusOK, map[string]any{
		"results": results, "paging": map[string]any{"total": len(results), "offset": 0, "limit": 30},
	}}
}

func (s *Server) cancel(r *http.Request, _ map[string]any) answer {
	p, denied := s.payment(r)
	if denied != nil {
		return *denied
	}
	switch p.Status {
	case "pending", "in_process":
		p.Status, p.Detail = "cancelled", "by_collector"
		s.notify(p, "payment.updated")
	case "cancelled":
	default:
		return problem(http.StatusBadRequest, "The action requested is not valid for the current payment state", 2018)
	}
	return answer{http.StatusOK, p.body()}
}

func (s *Server) refund(r *http.Request, body map[string]any) answer {
	p, denied := s.payment(r)
	if denied != nil {
		return *denied
	}
	key := r.Header.Get("X-Idempotency-Key")
	if id, done := s.keys[key]; done {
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
	f := p.addRefund(s.newID(), amount, s.Now())
	s.keys[key] = f.ID
	s.notify(p, "payment.updated")
	return answer{http.StatusCreated, p.refundBody(f)}
}

func (s *Server) newID() int64 {
	s.lastID++
	return s.lastID
}

// payment finds the request's payment. Another seller's reads as missing.
func (s *Server) payment(r *http.Request) (*payment, *answer) {
	seller, denied := s.seller(r)
	if denied != nil {
		return nil, denied
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p := s.payments[id]
	if p == nil || p.Seller != seller {
		return nil, new(problem(http.StatusNotFound, "Payment not found", 2000))
	}
	return p, nil
}
