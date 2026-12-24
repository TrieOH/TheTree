package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/audit"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// queue is a job queue that answers err, and what it was given.
func queue(t *testing.T, err error) (libjobs.Enqueuer, matchers.ArgumentCaptor[libjobs.Job]) {
	t.Helper()
	q := mock.Mock[libjobs.Enqueuer](mock.NewMockController(t))
	given := mock.Captor[libjobs.Job]()
	mock.When(q.Enqueue(mock.AnyContext(), given.Capture())).ThenReturn(err)
	return q, given
}

func entries(w *testseed.World) int { return testseed.Read[int](w, "SELECT count(*) FROM audit_log") }

var errDown = errors.New("down")

func TestRecordNeedsATransactionAndReportsFailure(t *testing.T) {
	w := testseed.New(t)
	id := uuid.New()
	event := audit.Event{Action: models.AuditProjectDeleted, Target: &id}
	record := func(w *testseed.World, e audit.Event) error {
		return w.Tx.WithinTx(t.Context(), func(ctx context.Context) error { return w.Audit.Record(ctx, e) })
	}

	err := w.Audit.Record(t.Context(), event)
	if err == nil || !strings.Contains(err.Error(), "outside a transaction") || entries(w) != 0 {
		t.Fatalf("outside a transaction: err = %v, %d entries", err, entries(w))
	}
	err = record(w, event)
	if err != nil || testseed.Read[uuid.UUID](w, "SELECT project_id FROM audit_log WHERE important") != id {
		t.Fatalf("err = %v, %d entries", err, entries(w))
	}
	err = record(w.Hook(func(sql string) error {
		if testseed.IsQuery(sql, "InsertAuditEntry") {
			return errDown
		}
		return nil
	}), event)
	if !errors.Is(err, errDown) {
		t.Fatalf("err = %v, want the write's", err)
	}
	err = record(w, audit.Event{Action: "nobody.declared"})
	if err == nil || !strings.Contains(err.Error(), "no rule in the catalog") {
		t.Fatalf("err = %v, want unknown action", err)
	}
}

func TestObserveHandsAFailedWriteToAJob(t *testing.T) {
	w := testseed.New(t)
	// Another transaction has the table, so a write waits.
	lock, err := w.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(context.WithoutCancel(t.Context())) }()
	_, err = lock.Exec(t.Context(), "LOCK TABLE audit_log")
	if err != nil {
		t.Fatal(err)
	}
	for name, w := range map[string]*testseed.World{"failing": testseed.Broken(t, errDown), "hanging": w} {
		t.Run(name, func(t *testing.T) {
			q, given := queue(t, nil)
			start := time.Now()
			audit.New(w.DB, q).Observe(t.Context(), audit.Event{Action: models.AuditUserLogin})
			if took := time.Since(start); took > 800*time.Millisecond {
				t.Errorf("held the caller up for %s", took)
			}
			if len(given.Values()) != 1 {
				t.Fatalf("got %d jobs, want 1", len(given.Values()))
			}
			// The entry survives the queue's JSON.
			env, err := libjobs.Encode(t.Context(), given.Last())
			if err != nil {
				t.Fatal(err)
			}
			var entry models.AuditEntry
			err = json.Unmarshal(env.Args, &entry)
			if err != nil || entry.Action != models.AuditUserLogin || entry.ID == uuid.Nil() || entry.OccurredAt.IsZero() {
				t.Fatalf("entry = %+v, err = %v", entry, err)
			}
		})
	}
	// Nothing left to try: it must still return.
	q, _ := queue(t, errDown)
	audit.New(testseed.Broken(t, errDown).DB, q).Observe(t.Context(), audit.Event{Action: models.AuditUserLogin})
}

func TestObserveOutlivesTheRequestAndItsTransaction(t *testing.T) {
	w := testseed.New(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := w.Tx.WithinTx(ctx, func(ctx context.Context) error {
		cancel()
		w.Audit.Observe(ctx, audit.Event{Action: models.AuditUserLogin})
		return errDown
	})
	if err == nil || entries(w) != 1 {
		t.Fatalf("err = %v, %d entries; want a failed transaction and its entry", err, entries(w))
	}
}
