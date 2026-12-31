package authn

import (
	"IdentityX/gen/errs"
	"errors"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/httpserver"
)

const (
	stranger = "203.0.113.7"
	owner    = "198.51.100.1"
)

var victim = account{email: "victim@trieoh.com"}

// login makes one attempt that ends with result, and reports how long it was
// held back and whether it was refused.
func login(t *testing.T, l *loginLimit, client string, acc account, result error) (waited time.Duration, refused bool) {
	t.Helper()
	start := time.Now()
	done, err := l.admit(t.Context(), client, acc)
	if errors.Is(err, httpserver.ErrRateLimited) {
		return 0, true
	}
	if err != nil {
		t.Fatal(err)
	}
	done(result)
	return time.Since(start), false
}

func TestAStrangerRunsOutOfAttemptsButTheOwnerGetsIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLoginLimit()
		tried := 0
		for range 1000 {
			if _, refused := login(t, l, stranger, victim, errs.ErrInvalidCredentials); !refused {
				tried++
			}
		}
		if tried != 10 {
			t.Errorf("the stranger tried %d passwords, want 10", tried)
		}
		if _, refused := login(t, l, owner, victim, nil); refused {
			t.Error("the owner was locked out")
		}
		if _, refused := login(t, l, stranger, account{email: "stranger@trieoh.com"}, nil); refused {
			t.Error("the stranger can't use their own account")
		}
		time.Sleep(30 * time.Second)
		if _, refused := login(t, l, stranger, victim, errs.ErrInvalidCredentials); refused {
			t.Error("no attempt came back after 30 seconds")
		}
		if _, refused := login(t, l, stranger, victim, errs.ErrInvalidCredentials); !refused {
			t.Error("more than one attempt came back")
		}
	})
}

func TestManyAddressesOnlySlowTheAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLoginLimit()
		for i := range 1000 {
			login(t, l, "bot-"+string(rune('a'+i%500)), victim, errs.ErrInvalidCredentials)
		}
		waited, refused := login(t, l, owner, victim, nil)
		if refused || waited != slowDown {
			t.Errorf("owner: waited %v, refused %v; want %v and let in", waited, refused, slowDown)
		}
		if waited, _ = login(t, l, owner, account{email: victim.email, project: uuid.New()}, nil); waited != 0 {
			t.Errorf("the same email in another project waited %v", waited)
		}
		time.Sleep(failuresExpire)
		if waited, _ = login(t, l, owner, victim, nil); waited != 0 {
			t.Errorf("still waited %v after the failures expired", waited)
		}
	})
}

func TestOneAddressAcrossAccountsRunsOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLoginLimit()
		tried := 0
		for range 200 {
			if _, refused := login(t, l, stranger, account{email: uuid.New().String()}, errs.ErrInvalidCredentials); !refused {
				tried++
			}
		}
		if tried != 50 {
			t.Errorf("tried %d accounts, want 50", tried)
		}
	})
}

func TestOnlyFailedLoginsCount(t *testing.T) {
	l := newLoginLimit()
	for _, result := range []error{nil, errors.New("database down")} {
		for range 200 {
			if _, refused := login(t, l, owner, victim, result); refused {
				t.Fatalf("refused after logins that ended with %v", result)
			}
		}
	}
	if l.onAccount.Len()+l.onAny.Len()+len(l.failures) != 0 {
		t.Error("logins that didn't fail left something behind")
	}
}

func TestLoginsSentAtOnceCantSlipPast(t *testing.T) {
	l := newLoginLimit()
	admitted := 0
	for range 100 { // none has finished
		_, err := l.admit(t.Context(), stranger, victim)
		if err == nil {
			admitted++
		}
	}
	if admitted != 10 {
		t.Errorf("%d logins ran at once, want 10", admitted)
	}
}
