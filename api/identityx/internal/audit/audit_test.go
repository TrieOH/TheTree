package audit

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/clientinfo"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

// store keeps what it's given, after an optional delay or failure.
type store struct {
	entries []models.AuditEntry
	err     error
	hang    bool
}

func (s *store) Append(ctx context.Context, e models.AuditEntry) error {
	if s.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	if s.err != nil {
		return s.err
	}
	s.entries = append(s.entries, e)
	return nil
}

type queue struct {
	jobs []libjobs.Job
	err  error
}

func (q *queue) Enqueue(_ context.Context, job libjobs.Job) error {
	if q.err != nil {
		return q.err
	}
	q.jobs = append(q.jobs, job)
	return nil
}

// inTx is a context that carries a transaction, as far as Record can tell.
func inTx(ctx context.Context) context.Context {
	return context.WithValue(ctx, database.TxKeyValue, "tx")
}

func fields(t *testing.T, raw *json.RawMessage) map[string]any {
	t.Helper()
	if raw == nil {
		return nil
	}
	var out map[string]any
	err := json.Unmarshal(*raw, &out)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func observe(t *testing.T, ctx context.Context, e Event) models.AuditEntry { //nolint:revive // t first, as every helper here
	t.Helper()
	s := &store{}
	New(s, &queue{}).Observe(ctx, e)
	if len(s.entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(s.entries))
	}
	return s.entries[0]
}

func TestOnlyAllowedValuesAreStored(t *testing.T) {
	entry := observe(t, t.Context(), Event{
		Action: models.AuditOAuthProviderUpdated,
		Before: Fields{"client_id": "old-id", "client_secret": "s3cret-1", "callback_url": "https://a.test"},
		After: Fields{
			"client_id": "new-id", "client_secret": "s3cret-2", "callback_url": "https://a.test",
			// nobody listed these: a new field is safe by default
			"cpf": "123.456.789-09", "password": "hunter2", "metadata": map[string]any{"token": "abc"},
		},
	})
	before, after := fields(t, entry.Before), fields(t, entry.After)
	if before["client_id"] != "old-id" || after["client_id"] != "new-id" {
		t.Errorf("allowed change not kept: %v -> %v", before, after)
	}
	if _, ok := after["callback_url"]; ok {
		t.Error("an unchanged field was stored")
	}
	for _, name := range []string{"client_secret", "cpf", "password", "metadata"} {
		if after[name] != Redacted {
			t.Errorf("%s = %v, want it redacted", name, after[name])
		}
	}
	raw := string(*entry.Before) + string(*entry.After)
	for _, secret := range []string{"s3cret", "123.456", "hunter2", "abc"} {
		if strings.Contains(raw, secret) {
			t.Errorf("%q leaked into the entry: %s", secret, raw)
		}
	}
}

func TestAllowedFieldsNeverHoldDocumentsOrTaxIDs(t *testing.T) {
	entry := observe(t, t.Context(), Event{Action: models.AuditProjectUpdated, After: Fields{
		"name":     "Joana da Silva 12345678909 ME",
		"logo_url": map[string]any{"nested": "x"},
	}})
	got := fields(t, entry.After)
	if got["name"] != "Joana da Silva "+Redacted+" ME" || got["logo_url"] != Redacted {
		t.Fatalf("got %v", got)
	}
	for _, id := range []string{"123.456.789-09", "12345678909", "12.345.678/0001-95", "12345678000195", "12.ABC.345/01DE-35"} {
		if s := cleanText("x " + id + " y"); s != "x "+Redacted+" y" {
			t.Errorf("cleanText(%q) = %q", id, s)
		}
	}
	if s := cleanText("App 2026, sala 12"); s != "App 2026, sala 12" {
		t.Errorf("an ordinary name was changed: %q", s)
	}
}

func TestPlainValues(t *testing.T) {
	id := uuid.New()
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	entry := observe(t, t.Context(), Event{Action: models.AuditAPIKeyCreated, After: Fields{
		"name": "ci\x00\xff", "subject_id": &id, "expires_at": &at,
	}})
	got := fields(t, entry.After)
	if got["name"] != "ci" || got["subject_id"] != id.String() || got["expires_at"] != "2026-12-21T10:00:00Z" {
		t.Fatalf("got %v", got)
	}
	entry = observe(t, t.Context(), Event{Action: models.AuditAPIKeyCreated, After: Fields{"expires_at": (*time.Time)(nil)}})
	if v, ok := fields(t, entry.After)["expires_at"]; !ok || v != nil {
		t.Fatalf("an unset value must be null, got %v", v)
	}
}

// Every field that could name a person or a credential stays off every
// allowlist, whoever edits the catalog next.
func TestCatalogAllowsNothingSensitive(t *testing.T) {
	for action, r := range catalog {
		if r.target == "" {
			t.Errorf("%s has no target type", action)
		}
		for _, f := range r.fields {
			for _, word := range []string{"password", "secret", "token", "hash", "cpf", "cnpj", "tax", "legal", "email", "phone"} {
				if strings.Contains(f, word) {
					t.Errorf("%s allows %q", action, f)
				}
			}
		}
	}
	for _, a := range []models.AuditAction{
		models.AuditProjectCreated, models.AuditProjectTransferred, models.AuditProjectDeleted,
		models.AuditProjectMemberRoleChanged, models.AuditOrganizationMemberRoleChanged, models.AuditPlatformRoleGranted,
		models.AuditAPIKeyCreated, models.AuditAPIKeyRevoked, models.AuditProjectDomainVerified, models.AuditProjectDomainUnverified,
	} {
		if !catalog[a].important {
			t.Errorf("%s must be important", a)
		}
	}
	for _, a := range []models.AuditAction{models.AuditUserLogin, models.AuditUserTokenRefreshed} {
		if catalog[a].important {
			t.Errorf("%s must be routine", a)
		}
	}
}

func TestActorComesFromTheContext(t *testing.T) {
	human, key := uuid.New(), uuid.New()
	ip, ua := "203.0.113.7", "curl/8"
	request := clientinfo.With(t.Context(), clientinfo.Info{IP: &ip, UserAgent: &ua})
	as := func(typ models.ActorType, cred models.Credential) context.Context {
		return models.WithIdentity(request, &models.Identity{Sub: models.Subject{ID: human, Type: typ}, Cred: cred})
	}
	token := models.Credential{Type: models.TokenCredentialType}
	for name, tc := range map[string]struct {
		ctx     context.Context
		actor   *uuid.UUID
		kind    models.AuditActorKind
		want    *uuid.UUID
		wantKey *uuid.UUID
		wantIP  bool
	}{
		"human":                                 {ctx: as(models.HumanActorType, token), kind: models.AuditActorHuman, want: &human, wantIP: true},
		"service":                               {ctx: as(models.ServiceActorType, token), kind: models.AuditActorService, want: &human, wantIP: true},
		"machine":                               {ctx: as(models.MachineActorType, token), kind: models.AuditActorService, want: &human, wantIP: true},
		"api key":                               {ctx: as(models.HumanActorType, models.Credential{Type: models.APIKeyCredentialType, ID: &key}), kind: models.AuditActorAPIKey, want: &human, wantKey: &key, wantIP: true},
		"explicit":                              {ctx: request, actor: &human, kind: models.AuditActorHuman, want: &human, wantIP: true},
		"nobody known":                          {ctx: request, kind: models.AuditActorHuman, wantIP: true},
		"system":                                {ctx: AsSystem(t.Context()), kind: models.AuditActorSystem},
		"system, in a request of somebody else": {ctx: AsSystem(as(models.HumanActorType, token)), kind: models.AuditActorSystem},
	} {
		t.Run(name, func(t *testing.T) {
			e := observe(t, tc.ctx, Event{Action: models.AuditUserLogin, Actor: tc.actor})
			same := func(a, b *uuid.UUID) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
			if e.ActorKind != tc.kind || !same(e.ActorID, tc.want) || !same(e.APIKeyID, tc.wantKey) || (e.IP != nil) != tc.wantIP {
				t.Fatalf("got kind=%s actor=%v key=%v ip=%v", e.ActorKind, e.ActorID, e.APIKeyID, e.IP)
			}
		})
	}
}

// A project's server names its users' IPs, not those of whoever else acts in
// the project.
func TestANamedIPCountsForTheKeysOwnUsers(t *testing.T) {
	project, id := uuid.New(), uuid.New()
	request := httpserver.WithClient(t.Context(), httpserver.Client{Peer: "192.0.2.50", Project: project.String(), IP: "198.51.100.4"})
	as := func(of *uuid.UUID) context.Context {
		return models.WithIdentity(request, &models.Identity{Sub: models.Subject{ID: id, Type: models.HumanActorType, ProjectID: of}})
	}
	for name, tc := range map[string]struct {
		ctx  context.Context
		want string
	}{
		"a login to the project":     {request, "198.51.100.4"},
		"the project's user":         {as(&project), "198.51.100.4"},
		"its admin, of the platform": {as(nil), "192.0.2.50"},
	} {
		t.Run(name, func(t *testing.T) {
			e := observe(t, tc.ctx, Event{Action: models.AuditUserLogin, ProjectID: &project})
			if e.IP == nil || *e.IP != tc.want {
				t.Fatalf("IP = %v, want %s", e.IP, tc.want)
			}
		})
	}
}

func TestRecordNeedsATransactionAndReportsFailure(t *testing.T) {
	id := uuid.New()
	event := Event{Action: models.AuditProjectDeleted, Target: &id}
	s := &store{}
	log := New(s, &queue{})
	err := log.Record(t.Context(), event)
	if !errors.Is(err, errNoTransaction) || len(s.entries) != 0 {
		t.Fatalf("outside a transaction: err = %v, %d entries", err, len(s.entries))
	}
	err = log.Record(inTx(t.Context()), event)
	if err != nil || len(s.entries) != 1 || !s.entries[0].Important || *s.entries[0].ProjectID != id {
		t.Fatalf("err = %v, entries = %+v", err, s.entries)
	}
	s.err = errors.New("down")
	err = log.Record(inTx(t.Context()), event)
	if !errors.Is(err, s.err) {
		t.Fatalf("err = %v, want the write's", err)
	}
	err = log.Record(inTx(t.Context()), Event{Action: "nobody.declared"})
	if !errors.Is(err, errUnknownAction) {
		t.Fatalf("err = %v, want unknown action", err)
	}
}

func TestObserveHandsAFailedWriteToAJob(t *testing.T) {
	for name, s := range map[string]*store{"failing": {err: errors.New("down")}, "hanging": {hang: true}} {
		t.Run(name, func(t *testing.T) {
			q := &queue{}
			start := time.Now()
			New(s, q).Observe(t.Context(), Event{Action: models.AuditUserLogin})
			if took := time.Since(start); took > observeTimeout+500*time.Millisecond {
				t.Errorf("held the caller up for %s", took)
			}
			if len(q.jobs) != 1 {
				t.Fatalf("got %d jobs, want 1", len(q.jobs))
			}
			// The entry survives the queue's JSON.
			env, err := libjobs.Encode(t.Context(), q.jobs[0])
			if err != nil {
				t.Fatal(err)
			}
			var args AppendArgs
			err = json.Unmarshal(env.Args, &args)
			if err != nil || args.Entry.Action != models.AuditUserLogin || args.Entry.ID == uuid.Nil() || args.Entry.OccurredAt.IsZero() {
				t.Fatalf("args = %+v, err = %v", args, err)
			}
		})
	}
	// Nothing left to try: it must still return.
	New(&store{err: errors.New("down")}, &queue{err: errors.New("down")}).Observe(t.Context(), Event{Action: models.AuditUserLogin})
}

func TestObserveOutlivesTheRequestAndItsTransaction(t *testing.T) {
	ctx, cancel := context.WithCancel(inTx(t.Context()))
	cancel()
	s := &recordingStore{}
	New(s, &queue{}).Observe(ctx, Event{Action: models.AuditUserLogin})
	if s.err != nil || s.tx != nil {
		t.Fatalf("ctx err = %v, tx = %v; want neither", s.err, s.tx)
	}
}

type recordingStore struct {
	err error
	tx  any
}

func (s *recordingStore) Append(ctx context.Context, _ models.AuditEntry) error {
	s.err, s.tx = ctx.Err(), ctx.Value(database.TxKeyValue)
	return nil
}

func TestNilLogRecordsNothing(t *testing.T) {
	var log *Log
	log.Observe(t.Context(), Event{Action: models.AuditUserLogin})
	err := log.Record(t.Context(), Event{Action: models.AuditProjectCreated})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCutoffs(t *testing.T) {
	routine, important := Cutoffs(time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC))
	if !routine.Equal(time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC)) || !important.Equal(time.Date(2021, 12, 21, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("routine = %s, important = %s", routine, important)
	}
}

// Actions is the catalog's, for the test that compares it with the spec.
func TestActionsAreSorted(t *testing.T) {
	if !slices.IsSorted(Actions()) || len(Actions()) != len(catalog) {
		t.Fatal("Actions must list the whole catalog, sorted")
	}
}
