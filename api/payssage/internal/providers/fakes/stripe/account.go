package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"

	"payssage/internal/providers/fakes/script"
)

// account is a seller's full Stripe account.
type account struct {
	ID    string
	App   string // the secret key of the platform that made it
	Ready bool   // signed up and approved
}

type link struct{ account, returnURL, refreshURL string }

var signUpPage = template.Must(template.New("signup").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Fake Stripe</title>
<h1>Fake Stripe</h1>
<p>The real one takes about 10 pages, with an ID and a selfie. Nothing here is real.</p>
<form><button name="done" value="yes">Finish the sign-up</button> <button name="done" value="no">Leave halfway</button></form>`))

func (s *Server) createAccount(app App, _ form) answer {
	a := &account{ID: s.newID("acct"), App: app.SecretKey}
	s.accounts[a.ID] = a
	return answer{http.StatusOK, a.body()}
}

func (s *Server) readAccount(app App, f form) answer {
	a := s.accounts[f.PathValue("id")]
	if a == nil || a.App != app.SecretKey {
		return problem(http.StatusForbidden, "account_invalid", "The provided key does not have access to this account.")
	}
	return answer{http.StatusOK, a.body()}
}

func (a *account) body() map[string]any {
	b := realAnswer("account")
	b["id"], b["charges_enabled"], b["details_submitted"] = a.ID, a.Ready, a.Ready
	status := map[bool]string{true: "active", false: "inactive"}[a.Ready]
	b["capabilities"] = map[string]any{"card_payments": status, "pix_payments": status, "transfers": status}
	return b
}

func (s *Server) createLink(_ App, f form) answer {
	id := s.newID("link")
	s.links[id] = link{account: f.FormValue("account"), returnURL: f.FormValue("return_url"), refreshURL: f.FormValue("refresh_url")}
	return answer{http.StatusOK, map[string]any{"object": "account_link", "url": s.url + "/setup/" + id, "expires_at": s.Now().Unix() + 300}}
}

// signUp is the seller's side, in a browser. The link works once.
func (s *Server) signUp(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[r.PathValue("link")]
	if !ok {
		http.Error(w, "this link was used or expired", http.StatusNotFound)
		return
	}
	switch r.URL.Query().Get("done") {
	case "":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = signUpPage.Execute(w, nil)
		return
	case "yes":
		s.accounts[l.account].Ready = true
		s.notify(l.account, "account.updated", s.accounts[l.account].body())
	}
	delete(s.links, r.PathValue("link"))
	// The addresses came from Payssage, which holds the platform's key.
	http.Redirect(w, r, l.returnURL, http.StatusFound)
}

// deauthorize ends the platform's access. It isn't in the recordings: it's
// from Stripe's docs.
func (s *Server) deauthorize(app App, f form) answer {
	id := f.FormValue("stripe_user_id")
	a := s.accounts[id]
	if a == nil || a.App != app.SecretKey || f.FormValue("client_id") != app.ClientID {
		return problem(http.StatusBadRequest, "invalid_client", "This application is not connected to that account.")
	}
	s.notify(id, "account.application.deauthorized", map[string]any{"id": app.ClientID, "object": "application"})
	delete(s.accounts, id)
	return answer{http.StatusOK, map[string]any{"stripe_user_id": id}}
}

// Set gives one payment its outcome and sends the webhook.
func (s *Server) Set(id string, o Outcome) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.payments[id]
	if p == nil {
		return fmt.Errorf("no payment %s", id)
	}
	p.apply(o, s.Now())
	switch o {
	case Disputed:
		s.notify(p.Account, "charge.dispute.created", p.disputeBody())
	case Won, Lost:
		s.notify(p.Account, "charge.dispute.closed", p.disputeBody())
	default:
		s.notifyPayment(p)
	}
	return nil
}

func (s *Server) notifyPayment(p *payment) {
	kind := map[string]string{"succeeded": "succeeded", "canceled": "canceled", "requires_payment_method": "payment_failed", "requires_action": "requires_action"}[p.Status]
	s.notify(p.Account, "payment_intent."+kind, p.body(false))
}

func (s *Server) notify(accountID, kind string, object any) {
	app := s.apps[s.accounts[accountID].App]
	body, _ := json.Marshal(map[string]any{
		"id": s.newID("evt"), "object": "event", "type": kind, "account": accountID, "created": s.Now().Unix(), "livemode": false,
		"data": map[string]any{"object": object},
	})
	ts := strconv.FormatInt(s.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(app.WebhookSecret))
	_, _ = fmt.Fprintf(mac, "%s.%s", ts, body)
	header := http.Header{}
	header.Set("Content-Type", "application/json; charset=utf-8")
	header.Set("Stripe-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
	s.OnWebhook(script.Webhook{URL: app.WebhookURL, Header: header, Body: body})
}

// controlApp adds a platform by hand, for local development: the webhook
// address is only known once the collector is saved.
func (s *Server) controlApp(w http.ResponseWriter, r *http.Request) {
	var app App
	err := json.NewDecoder(r.Body).Decode(&app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.AddApp(app)
	w.WriteHeader(http.StatusNoContent)
}
