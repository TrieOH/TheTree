package authn

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"IdentityX/gen/errs"
	"IdentityX/models"
)

// full returns a queue with every turn taken.
func full(t *testing.T) (q *passwordQueue, leave func()) {
	t.Helper()
	q = newPasswordQueue()
	for range passwordsAtOnce {
		var err error
		leave, err = q.enter(t.Context())
		if err != nil {
			t.Fatal(err)
		}
	}
	return q, leave
}

func TestAPasswordWaitsForItsTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q, leave := full(t)
		time.AfterFunc(3*time.Second, leave)
		start := time.Now()
		_, err := q.enter(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if waited := time.Since(start); waited != 3*time.Second {
			t.Errorf("waited %s, want 3s", waited)
		}
	})
}

func TestAPasswordIsToldToRetryAfterTheWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q, _ := full(t)
		start := time.Now()
		_, err := q.enter(t.Context())
		if !errors.Is(err, errs.ErrPasswordQueueFull) {
			t.Fatalf("err = %v, want ErrPasswordQueueFull", err)
		}
		if waited := time.Since(start); waited != passwordWait {
			t.Errorf("waited %s, want %s", waited, passwordWait)
		}
	})
}

func TestACallerWhoLeavesStopsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q, _ := full(t)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := q.enter(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want the caller's own deadline", err)
		}
	})
}

// The link works once, so a full queue must refuse before spending it.
// ActionTokens is nil here: reaching it would panic.
func TestAFullQueueDoesNotSpendAResetLink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := New(Deps{})
		o.passwords, _ = full(t)
		err := o.PostResetPassword(t.Context(), models.ResetPasswordInput{Token: "link", Password: "new password"})
		if !errors.Is(err, errs.ErrPasswordQueueFull) {
			t.Fatalf("err = %v, want ErrPasswordQueueFull", err)
		}
	})
}
