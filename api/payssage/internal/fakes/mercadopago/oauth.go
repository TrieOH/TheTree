package mercadopago

import (
	"cmp"
	"context"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"uuid"
)

// tokenSeconds is how long an access token lasts: 180 days.
const tokenSeconds = 15552000

var consent = template.Must(template.New("consent").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Fake MercadoPago</title>
<h1>Fake MercadoPago</h1>
<p>Connect a made-up seller to app {{.Get "client_id"}}? Nothing here is real.</p>
<form action="authorization/answer">
<input type="hidden" name="state" value="{{.Get "state"}}">
<label>Seller number <input name="seller" value="{{.Get "seller"}}" inputmode="numeric"></label>
<button name="approve" value="yes">Approve</button>
<button name="approve" value="no">Refuse</button>
</form>`))

func (s *Server) consentPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if s.appNamed(q.Get("client_id")).ClientID == "" || q.Get("redirect_uri") != s.app.RedirectURI {
		http.Error(w, "unknown client_id or redirect_uri", http.StatusBadRequest)
		return
	}
	// Everyone starts with a seller of their own.
	q.Set("seller", strconv.FormatInt(newID(), 10))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = consent.Execute(w, q)
}

func (s *Server) consentAnswer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	params := url.Values{"state": {q.Get("state")}}
	if q.Get("approve") == "yes" {
		seller, err := strconv.ParseInt(q.Get("seller"), 10, 64)
		if err != nil || seller <= 0 {
			http.Error(w, "the seller must be a number", http.StatusBadRequest)
			return
		}
		code, err := s.approve(r.Context(), seller)
		if err != nil {
			http.Error(w, "try again", http.StatusInternalServerError)
			return
		}
		params.Set("code", code)
	} else {
		params.Set("error", "access_denied")
	}
	http.Redirect(w, r, s.app.RedirectURI+"?"+params.Encode(), http.StatusFound)
}

// approve is a seller accepting the connection. It returns the code that
// MercadoPago puts in the redirect. Codes and tokens name their seller, which
// is how the fake finds the account.
func (s *Server) approve(ctx context.Context, seller int64) (string, error) {
	code := secret("TG", seller)
	return code, s.update(ctx, seller, func(a *Account) error {
		a.Codes[code] = true
		return nil
	})
}

// Approve is approve for a test.
func (s *Server) Approve(seller int64) string {
	code, _ := s.approve(context.Background(), seller)
	return code
}

// Disconnect is a seller removing the app on MercadoPago's own site.
func (s *Server) Disconnect(seller int64, clientID string) {
	_ = s.update(context.Background(), seller, func(a *Account) error {
		s.forget(a, seller, clientID)
		return nil
	})
}

// disconnected is Payssage removing it.
func (s *Server) disconnected(a *Account, r *http.Request, _ map[string]any) answer {
	seller, clientID := bearerSeller(r, nil), r.PathValue("app")
	if r.PathValue("user") != strconv.FormatInt(seller, 10) || a.app(bearer(r)) != clientID {
		return problem(http.StatusNotFound, "not found", 0)
	}
	s.forget(a, seller, clientID)
	return answer{http.StatusOK, map[string]any{"user_id": seller, "app_id": clientID, "msg": "Autorización eliminada"}}
}

// forget kills the tokens of every connection to the app, and sends the
// webhook. It comes whoever disconnected.
func (s *Server) forget(a *Account, seller int64, clientID string) {
	delete(a.Tokens, clientID)
	s.sign(a, s.appNamed(clientID), "mp-connect", "application.deauthorized", strconv.FormatInt(seller, 10), map[string]any{"id": strconv.FormatInt(seller, 10)}, seller)
}

func (s *Server) token(a *Account, _ *http.Request, body map[string]any) answer {
	app := s.appNamed(text(body["client_id"]))
	if app.ClientID == "" || text(body["client_secret"]) != app.ClientSecret {
		return problem(http.StatusBadRequest, "invalid client_id or client_secret", 0)
	}
	code, refresh := text(body["code"]), text(body["refresh_token"])
	live := a.Tokens[app.ClientID]
	renewed := slices.IndexFunc(live, func(p tokenPair) bool { return p.Refresh == refresh })
	switch {
	case text(body["grant_type"]) == "client_credentials": // the app itself, to check its secret
		return answer{http.StatusOK, map[string]any{"access_token": "APP_USR-app", "token_type": "Bearer", "expires_in": tokenSeconds}} //nolint:gosec // made up
	case text(body["grant_type"]) == "authorization_code" && a.Codes[code]:
		delete(a.Codes, code)
	case text(body["grant_type"]) == "refresh_token" && renewed >= 0:
	default:
		return problem(http.StatusBadRequest, "Error validating grant. Your authorization code or refresh token is invalid", 0)
	}
	seller := s.tokenSeller(nil, body)
	pair := tokenPair{Access: secret("APP_USR", seller), Refresh: secret("TG", seller)}
	// A connection has its own pair. Renewing replaces that one at once, and
	// connecting again leaves the others alone.
	if renewed >= 0 {
		live[renewed] = pair
	} else {
		live = append(live, pair)
	}
	a.Tokens[app.ClientID] = live
	return answer{http.StatusOK, map[string]any{
		"access_token": pair.Access, "refresh_token": pair.Refresh, "token_type": "Bearer", "expires_in": tokenSeconds,
		"scope": "offline_access read write", "user_id": seller, "public_key": "APP_USR-public-" + strconv.FormatInt(seller, 10),
		"live_mode": true,
	}}
}

var unauthorized = answer{http.StatusUnauthorized, map[string]any{"code": "unauthorized", "message": "invalid access token"}}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func bearerSeller(r *http.Request, _ map[string]any) int64 { return sellerIn(bearer(r)) }

func (s *Server) tokenSeller(_ *http.Request, body map[string]any) int64 {
	return sellerIn(cmp.Or(text(body["code"]), text(body["refresh_token"])))
}

// secret is a random token with its seller in it: KIND-seller-random.
func secret(kind string, seller int64) string {
	return kind + "-" + strconv.FormatInt(seller, 10) + "-" + uuid.New().String()
}

func sellerIn(token string) int64 {
	_, rest, _ := strings.Cut(token, "-")
	number, _, _ := strings.Cut(rest, "-")
	seller, _ := strconv.ParseInt(number, 10, 64)
	return seller
}
