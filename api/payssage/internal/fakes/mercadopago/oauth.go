package mercadopago

import (
	"html/template"
	"net/http"
	"net/url"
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
<label>Seller number <input name="seller" value="9000000002" inputmode="numeric"></label>
<button name="approve" value="yes">Approve</button>
<button name="approve" value="no">Refuse</button>
</form>`))

func (s *Server) consentPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != s.app.ClientID || q.Get("redirect_uri") != s.app.RedirectURI {
		http.Error(w, "unknown client_id or redirect_uri", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = consent.Execute(w, q)
}

func (s *Server) consentAnswer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	seller, err := strconv.ParseInt(q.Get("seller"), 10, 64)
	if err != nil {
		http.Error(w, "the seller must be a number", http.StatusBadRequest)
		return
	}
	params := url.Values{"state": {q.Get("state")}}
	if q.Get("approve") == "yes" {
		params.Set("code", s.Approve(seller))
	} else {
		params.Set("error", "access_denied")
	}
	http.Redirect(w, r, s.app.RedirectURI+"?"+params.Encode(), http.StatusFound)
}

// Approve is a seller accepting the connection. It returns the code that
// MercadoPago puts in the redirect.
func (s *Server) Approve(seller int64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	code := "TG-" + uuid.New().String()
	s.codes[code] = seller
	return code
}

// Disconnect is a seller revoking the app: every token of theirs dies.
func (s *Server) Disconnect(seller int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropTokens(seller)
}

func (s *Server) dropTokens(seller int64) {
	for access, owner := range s.tokens {
		if owner == seller {
			delete(s.tokens, access)
		}
	}
	for refresh, access := range s.refresh {
		if s.tokens[access] == 0 {
			delete(s.refresh, refresh)
		}
	}
}

func (s *Server) token(_ *http.Request, body map[string]any) answer {
	if text(body["client_id"]) != s.app.ClientID || text(body["client_secret"]) != s.app.ClientSecret {
		return problem(http.StatusBadRequest, "invalid client_id or client_secret", 0)
	}
	var seller int64
	switch text(body["grant_type"]) {
	case "authorization_code":
		code := text(body["code"])
		seller = s.codes[code]
		delete(s.codes, code)
	case "refresh_token":
		seller = s.tokens[s.refresh[text(body["refresh_token"])]]
	}
	if seller == 0 {
		return problem(http.StatusBadRequest, "Error validating grant. Your authorization code or refresh token is invalid", 0)
	}
	return answer{http.StatusOK, s.issue(seller)}
}

// issue makes a seller's token pair. The previous one stops working at once.
func (s *Server) issue(seller int64) map[string]any {
	s.dropTokens(seller)
	access, refresh := "APP_USR-"+uuid.New().String(), "TG-"+uuid.New().String()
	s.tokens[access] = seller
	s.refresh[refresh] = access
	return map[string]any{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": tokenSeconds,
		"scope": "offline_access read write", "user_id": seller, "public_key": "APP_USR-public-" + strconv.FormatInt(seller, 10),
		"live_mode": true,
	}
}

func (s *Server) seller(r *http.Request) (int64, *answer) {
	seller := s.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	if seller == 0 {
		return 0, &answer{http.StatusUnauthorized, map[string]any{"code": "unauthorized", "message": "invalid access token"}}
	}
	return seller, nil
}
