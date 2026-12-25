package mercadopago

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

var page = template.Must(template.New("pay").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Fake MercadoPago</title>
<h1>Fake MercadoPago</h1>
<p>A made-up {{if eq .Payment.Method "pix"}}Pix{{else}}card payment{{end}} of R$ {{.Amount}}. No money moves.</p>
<p>Now: <strong>{{.Payment.Status}}</strong> ({{.Payment.Detail}})</p>
<form method="post">
{{range .Choices}}<button name="outcome" value="{{.}}">{{.}}</button>
{{end}}</form>`))

// choices are what can happen next to a payment, picked by a person.
func (p *payment) choices() []Outcome {
	switch {
	case p.Method == pix && p.Status == "pending":
		return []Outcome{Approved, Expired}
	case p.Method == pix && p.Status == "cancelled":
		return []Outcome{Approved} // paid late
	case p.Status == "approved" && p.Method != pix:
		return []Outcome{Disputed}
	case p.Detail == outcomes[Disputed][1] && p.Status == "charged_back":
		return []Outcome{Won, Lost}
	case p.Status == "in_process", p.Detail == outcomes[Challenge][1]:
		return []Outcome{Approved, Declined, NoMoney, HighRisk}
	}
	return nil
}

var errNoPage = errors.New("no such payment")

// onPage runs fn on the payment whose page the request is for.
func (s *Server) onPage(w http.ResponseWriter, r *http.Request, fn func(*Account, *payment)) {
	seller, _ := strconv.ParseInt(r.PathValue("seller"), 10, 64)
	err := s.update(r.Context(), seller, func(a *Account) error {
		for _, p := range a.Payments {
			if p.Page == r.PathValue("page") {
				fn(a, p)
				return nil
			}
		}
		return errNoPage
	})
	if err != nil {
		http.Error(w, "no such payment", http.StatusNotFound)
	}
}

func (s *Server) payPage(w http.ResponseWriter, r *http.Request) {
	s.onPage(w, r, func(_ *Account, p *payment) { showPayment(w, p) })
}

func (s *Server) payAnswer(w http.ResponseWriter, r *http.Request) {
	s.onPage(w, r, func(a *Account, p *payment) {
		o := Outcome(r.PostFormValue("outcome"))
		if slices.Contains(p.choices(), o) {
			p.apply(o, s.Now())
			s.notify(a, p, "payment.updated")
		}
		showPayment(w, p)
	})
}

func showPayment(w http.ResponseWriter, p *payment) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, map[string]any{
		"Payment": p, "Amount": strconv.FormatFloat(reais(p.AmountCents), 'f', 2, 64), "Choices": p.choices(),
	})
}

// testCards are MercadoPago's own test numbers. Nothing else is taken.
var testCards = []string{"5031433215406351", "4235647728025682", "375365153556885", "5067766783888311"}

// holders are the names that pick an outcome, as on MercadoPago's test side.
var holders = map[string]Outcome{
	"APRO": Approved, "OTHE": Declined, "FUND": NoMoney, "SECU": WrongCode, "CONT": InReview,
}

// cardToken turns a made-up card into a one-time token. The token only says
// what will happen: the card isn't kept.
func (s *Server) cardToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CardNumber string `json:"card_number"`
		Cardholder struct{ Name string }
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if !slices.Contains(testCards, strings.ReplaceAll(in.CardNumber, " ", "")) {
		problem(http.StatusBadRequest, "sandbox: use one of MercadoPago's test cards, never a real one", 0).write(w)
		return
	}
	outcome := holders[strings.ToUpper(in.Cardholder.Name)]
	answer{http.StatusCreated, map[string]any{"id": string(outcome) + "." + strconv.FormatInt(newID(), 10), "status": "active"}}.write(w)
}

// tokenOutcome is what a card token says will happen, or "" to pick it on the
// page. An app without a card form can send one like "approved.1" itself.
func tokenOutcome(token string) Outcome {
	name, _, _ := strings.Cut(token, ".")
	if outcomes[Outcome(name)][0] == "" {
		return ""
	}
	return Outcome(name)
}

// madeUpPerson refuses anyone who could be real.
func madeUpPerson(email, document string) bool {
	return slices.Contains([]string{"12345678909", "19119119100", "12345678000195"}, document) &&
		(strings.HasSuffix(email, "@example.com") || strings.HasSuffix(email, "@testuser.com"))
}
