package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	payssage "sdk/payssage"
)

const payssageKey = "payssage-key"

// Payssage has the platform's wallet, and its sellers. A pix waits to be paid,
// and a card is charged at once. It says nothing on its own: Univents asks.
type Payssage struct {
	URL    string
	Wallet uuid.UUID

	mu      sync.Mutex
	sellers []payssage.Seller
	intents map[uuid.UUID]*payment
	refusal string // of the next payment
}

// payment is an intent, what it was asked with, and its refunds by their keys.
type payment struct {
	payssage.Intent

	asked   payssage.CreateIntentRequest
	refunds []payssage.Refund
	keys    []string
}

func newPayssage(t *testing.T) *Payssage {
	t.Helper()
	p := &Payssage{Wallet: uuid.NewV7(), intents: map[uuid.UUID]*payment{}}
	wallet, routes := "/wallets/"+p.Wallet.String(), http.NewServeMux()
	routes.HandleFunc("GET "+wallet, func(w http.ResponseWriter, _ *http.Request) { answer(w, payssage.Wallet{ID: p.Wallet}) })
	routes.HandleFunc("GET "+wallet+"/sellers", func(w http.ResponseWriter, _ *http.Request) { answer(w, items(p.sellers)) })
	routes.HandleFunc("POST /providers/{provider}/connect", p.connect)
	routes.HandleFunc("POST "+wallet+"/intents", p.checkout)
	routes.HandleFunc("GET /intents/{intent}", p.about(func(w http.ResponseWriter, _ *http.Request, i *payment) { answer(w, i.Intent) }))
	routes.HandleFunc("POST /intents/{intent}/cancel", p.about(p.cancel))
	routes.HandleFunc("GET /intents/{intent}/refunds", p.about(func(w http.ResponseWriter, _ *http.Request, i *payment) { answer(w, items(i.refunds)) }))
	routes.HandleFunc("POST /intents/{intent}/refunds", p.about(p.refund))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if r.Header.Get("X-Api-Key") != payssageKey {
			refuse(w, http.StatusUnauthorized, "not Univents' key")
			return
		}
		routes.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	p.URL = server.URL
	return p
}

// Seller connects a new seller to the wallet.
func (p *Payssage) Seller() payssage.Seller {
	p.mu.Lock()
	defer p.mu.Unlock()
	seller := payssage.Seller{ID: uuid.NewV7(), WalletID: p.Wallet, Provider: "mercadopago", Connected: true, PublicKey: "TEST-PUBLIC-KEY"}
	p.sellers = append(p.sellers, seller)
	return seller
}

// Refuse refuses the next payment.
func (p *Payssage) Refuse(why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refusal = why
}

// Intents are the payments so far, the oldest first.
func (p *Payssage) Intents() []payssage.Intent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]payssage.Intent, 0, len(p.intents))
	for _, i := range p.intents {
		out = append(out, i.Intent)
	}
	slices.SortFunc(out, func(a, b payssage.Intent) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out
}

// Asked is what a payment was asked with.
func (p *Payssage) Asked(intent uuid.UUID) payssage.CreateIntentRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.intents[intent].asked
}

// Refunds are the refunds of a payment.
func (p *Payssage) Refunds(intent uuid.UUID) []payssage.Refund {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.intents[intent].refunds)
}

// EndRefunds ends the refunds of a payment that are pending.
func (p *Payssage) EndRefunds(intent uuid.UUID, status payssage.RefundStatus) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for n := range p.intents[intent].refunds {
		if r := &p.intents[intent].refunds[n]; r.Status == payssage.RefundStatusPending {
			r.Status = status
		}
	}
}

func (p *Payssage) connect(w http.ResponseWriter, r *http.Request) {
	var in payssage.ConnectProviderRequest
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.WalletID == nil || *in.WalletID != p.Wallet || in.Flow != payssage.OAuthFlowSeller {
		refuse(w, http.StatusBadRequest, "connects a seller to the platform's wallet")
		return
	}
	answer(w, "https://"+r.PathValue("provider")+".test/consent?back="+url.QueryEscape(in.FinalRedirectURL))
}

func (p *Payssage) checkout(w http.ResponseWriter, r *http.Request) {
	var in payssage.CreateIntentRequest
	_ = json.NewDecoder(r.Body).Decode(&in)
	total := int64(0)
	for _, item := range in.Items {
		total += item.UnitPriceCents * int64(item.Quantity)
	}
	switch {
	case p.refusal != "":
		refuse(w, http.StatusBadRequest, p.refusal)
		p.refusal = ""
		return
	case !slices.ContainsFunc(p.sellers, func(s payssage.Seller) bool { return s.ID == in.SellerID }):
		refuse(w, http.StatusNotFound, "no such seller")
		return
	case total != in.AmountCents:
		refuse(w, http.StatusBadRequest, "the items don't add up to the amount")
		return
	}
	i := &payment{
		asked: in,
		ID:    uuid.NewV7(), WalletID: p.Wallet, SellerID: in.SellerID, AmountCents: in.AmountCents, Currency: in.Currency,
		Method: &in.Method, Items: in.Items, ExternalID: in.ExternalID, ExpiresAt: in.ExpiresAt, CreatedAt: time.Now(),
		Provider: "mercadopago", Status: payssage.IntentStatusSucceeded,
	}
	if in.Method == payssage.PaymentMethodPix {
		i.Status, i.Pix = payssage.IntentStatusPending, &payssage.Pix{QRCode: "000201...", QRCodeBase64: "iVBORw0KGgo="}
	}
	p.intents[i.ID] = i
	answer(w, i.Intent)
}

// about answers a request about a payment.
func (p *Payssage) about(serve func(http.ResponseWriter, *http.Request, *payment)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, _ := uuid.Parse(r.PathValue("intent"))
		i := p.intents[id]
		if i == nil {
			refuse(w, http.StatusNotFound, "no such payment")
			return
		}
		serve(w, r, i)
	}
}

func (p *Payssage) cancel(w http.ResponseWriter, _ *http.Request, i *payment) {
	if i.Status != payssage.IntentStatusPending {
		refuse(w, http.StatusConflict, "it isn't pending")
		return
	}
	i.Status = payssage.IntentStatusCancelled
	answer(w, i.Intent)
}

// refund gives the same refund back for the same key.
func (p *Payssage) refund(w http.ResponseWriter, r *http.Request, i *payment) {
	var in payssage.RefundRequest
	_ = json.NewDecoder(r.Body).Decode(&in)
	n := slices.Index(i.keys, in.IdempotencyKey)
	if n < 0 {
		amount := i.AmountCents
		if in.AmountCents != nil {
			amount = *in.AmountCents
		}
		n = len(i.keys)
		i.keys = append(i.keys, in.IdempotencyKey)
		i.refunds = append(i.refunds, payssage.Refund{
			ID: uuid.NewV7(), IntentID: i.ID, AmountCents: amount, Status: payssage.RefundStatusPending, Reason: in.Reason, CreatedAt: time.Now(),
		})
	}
	answer(w, i.refunds[n])
}

func items[T any](list []T) map[string][]T { return map[string][]T{"items": list} }

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func refuse(w http.ResponseWriter, status int, why string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payssage.APIError{Title: http.StatusText(status), Message: why})
}
