package app

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"uuid"

	"payssage/internal/authz"
	"payssage/internal/features/wallet_keys"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"
	"golang.org/x/time/rate"
)

const (
	// What one key may ask for, so a broken app can't slow the others down.
	keyRequestsPerSecond = 50
	keyRequestsBurst     = 100
)

// primitives signs callers in. People use IdentityX tokens. Apps use wallet
// keys, except Univents, whose IdentityX key works until its rework: it is
// the only one let through, named by the SHA-256 of the key.
func primitives(idx httpserver.Primitives, keys *wallet_keys.Operations, univentsKeySHA256 string) httpserver.Primitives {
	limits := keyLimits{byKey: map[uuid.UUID]*rate.Limiter{}}
	apiKey := func(next http.Handler) http.Handler {
		univents := idx.APIKey(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(authz.WithClaimedUser(r.Context(), r.Header.Get("X-Acting-User")))
			raw := r.Header.Get("X-API-Key")
			if raw == "" {
				httpserver.WriteError(w, r, httpserver.ErrMissingAPIKey)
				return
			}
			sum := sha256.Sum256([]byte(raw))
			if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(univentsKeySHA256)) == 1 {
				univents.ServeHTTP(w, r.WithContext(authz.WithUniventsKey(r.Context())))
				return
			}
			key, err := keys.Authenticate(r.Context(), raw)
			if err == nil && !limits.allow(key.ID) {
				w.Header().Set("Retry-After", "1")
				err = httpserver.ErrRateLimited
			}
			if err != nil {
				httpserver.WriteError(w, r, err)
				return
			}
			telemetry.Caller(r.Context(), key.ID.String(), "", "wallet_key")
			next.ServeHTTP(w, r.WithContext(authz.WithKey(r.Context(), key)))
		})
	}
	return httpserver.Primitives{
		JWT: func(next http.Handler) http.Handler {
			signedIn := idx.JWT(next)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				signedIn.ServeHTTP(w, r.WithContext(authz.WithSession(r.Context(), token)))
			})
		},
		APIKey: apiKey,
		Any: func(next http.Handler) http.Handler {
			viaKey, viaToken := apiKey(next), idx.Any(next)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-API-Key") != "" {
					viaKey.ServeHTTP(w, r)
					return
				}
				viaToken.ServeHTTP(w, r)
			})
		},
	}
}

// keyLimits holds a limit per key. Only real keys get one, so it stays small.
type keyLimits struct {
	mu    sync.Mutex
	byKey map[uuid.UUID]*rate.Limiter
}

func (l *keyLimits) allow(key uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byKey[key] == nil {
		l.byKey[key] = rate.NewLimiter(keyRequestsPerSecond, keyRequestsBurst)
	}
	return l.byKey[key].Allow()
}
