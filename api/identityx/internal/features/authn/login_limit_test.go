package authn

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/ovechkin-dm/mockio/v2/mock"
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
	if len(l.onAccount.used)+len(l.onAny.used)+len(l.failures) != 0 {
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

func TestOldFailuresAreSwept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLoginLimit()
		for range 50 {
			login(t, l, stranger, account{email: uuid.New().String()}, errs.ErrInvalidCredentials)
		}
		l.report(stranger, victim)
		time.Sleep(failuresExpire)
		login(t, l, owner, victim, nil)
		if n := len(l.onAccount.used) + len(l.onAny.used) + len(l.failures) + len(l.reported); n != 0 {
			t.Errorf("%d entries left", n)
		}
	})
}

// Whatever is sent after an address ran out, few refusals are reported.
func TestFewRefusalsAreReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLoginLimit()
		reported := func(acc func() account) (n int) {
			for range 500 {
				_, refused := login(t, l, stranger, acc(), errs.ErrInvalidCredentials)
				if refused && l.report(stranger, acc()) {
					n++
				}
			}
			return n
		}
		same := func() account { return victim }
		anyone := func() account { return account{email: uuid.New().String()} }
		if n := reported(same); n != 1 {
			t.Errorf("reported %d refusals on one account, want 1", n)
		}
		if n := reported(anyone); n != 1 {
			t.Errorf("reported %d refusals across accounts, want 1", n)
		}
		time.Sleep(reportEvery)
		if n := reported(same); n != 1 {
			t.Errorf("reported %d refusals a while later, want 1", n)
		}
	})
}

func TestAGivenUpLoginStopsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLoginLimit()
		l.failures[victim] = failures{count: slowAfter, last: time.Now()}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := l.admit(ctx, owner, victim)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v", err)
		}
	})
}

// PostLogin itself: a wrong password and an unknown email run out alike.
func TestPostLoginIsLimited(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()
	hash, err := crypto.Hash("Passw0rd!", crypto.Default)
	if err != nil {
		t.Fatal(err)
	}
	actor.PasswordHash = &hash
	actors := mock.Mock[ports.ActorRepo](ctrl)
	mock.When(actors.GetByEmail(mock.AnyContext(), mock.Equal(*actor.Email), mock.Any[*uuid.UUID]())).ThenReturn(&actor, nil)
	mock.When(actors.GetByEmail(mock.AnyContext(), mock.Equal("nobody@trieoh.com"), mock.Any[*uuid.UUID]())).ThenReturn(nil, database.ErrNotFound)
	ops := emailOps(t, ctrl, actors, actionMgr(mock.Mock[ports.ActionTokenRepo](ctrl)))

	for _, email := range []string{*actor.Email, "nobody@trieoh.com"} {
		in := models.IDXLoginInput{Email: email, Password: "wrong"}
		for i := range 10 {
			_, err = ops.PostLogin(t.Context(), in)
			if !errors.Is(err, errs.ErrInvalidCredentials) {
				t.Fatalf("%s, attempt %d: %v", email, i, err)
			}
		}
		in.Email = " " + email // the same account
		_, err = ops.PostLogin(t.Context(), in)
		if !errors.Is(err, httpserver.ErrRateLimited) {
			t.Errorf("%s, attempt 11: %v, want rate limited", email, err)
		}
	}
}

// A project's server names its users' IPs only for logins to that project.
func TestLoginsCountByTheUserOfTheProjectsServer(t *testing.T) {
	mine, other := uuid.New(), uuid.New()
	cases := []struct {
		name      string
		key       string // the scope of the key the server sent
		project   *uuid.UUID
		separated bool
	}{
		{"its own project", mine.String(), &mine, true},
		{"another project", mine.String(), &other, false},
		{"the platform with a platform key", models.PlatformKeyScope, nil, true},
		{"the platform with a project's key", mine.String(), nil, false},
		{"a project with a platform key", models.PlatformKeyScope, &mine, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := mock.NewMockController(t)
			actors := mock.Mock[ports.ActorRepo](ctrl)
			mock.When(actors.GetByEmail(mock.AnyContext(), mock.Any[string](), mock.Any[*uuid.UUID]())).ThenReturn(nil, database.ErrNotFound)
			ops := New(Deps{Actors: actors, Projects: mock.Mock[ports.ProjectRepo](ctrl)})
			from := func(ip string) error {
				ctx := httpserver.WithClient(t.Context(), httpserver.Client{Peer: "192.0.2.1", Project: tc.key, IP: ip})
				_, err := ops.PostLogin(ctx, models.IDXLoginInput{Email: "victim@trieoh.com", Password: "wrong", ProjectID: tc.project})
				return err
			}
			for range 11 {
				_ = from(stranger)
			}
			limited := errors.Is(from(owner), httpserver.ErrRateLimited)
			if limited == tc.separated {
				t.Errorf("after a stranger ran out, the owner was limited: %v", limited)
			}
		})
	}
}
