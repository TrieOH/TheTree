package audit

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/clientinfo"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
)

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

func entryOf(t *testing.T, ctx context.Context, e Event) models.AuditEntry { //nolint:revive // t first, as every helper here
	t.Helper()
	got, err := newEntry(ctx, e)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestOnlyAllowedValuesAreStored(t *testing.T) {
	entry := entryOf(t, t.Context(), Event{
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
	entry := entryOf(t, t.Context(), Event{Action: models.AuditProjectUpdated, After: Fields{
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
	at := new(time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	entry := entryOf(t, t.Context(), Event{Action: models.AuditAPIKeyCreated, After: Fields{
		"name": "ci\x00\xff", "subject_id": &id, "expires_at": at,
	}})
	got := fields(t, entry.After)
	if got["name"] != "ci" || got["subject_id"] != id.String() || got["expires_at"] != "2026-12-21T10:00:00Z" {
		t.Fatalf("got %v", got)
	}
	entry = entryOf(t, t.Context(), Event{Action: models.AuditAPIKeyCreated, After: Fields{"expires_at": (*time.Time)(nil)}})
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
	human, key := uuid.New(), new(uuid.New())
	ip, ua := new("203.0.113.7"), new("curl/8")
	request := clientinfo.With(t.Context(), clientinfo.Info{IP: ip, UserAgent: ua})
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
		"api key":                               {ctx: as(models.HumanActorType, models.Credential{Type: models.APIKeyCredentialType, ID: key}), kind: models.AuditActorAPIKey, want: &human, wantKey: key, wantIP: true},
		"explicit":                              {ctx: request, actor: &human, kind: models.AuditActorHuman, want: &human, wantIP: true},
		"nobody known":                          {ctx: request, kind: models.AuditActorHuman, wantIP: true},
		"system":                                {ctx: AsSystem(t.Context()), kind: models.AuditActorSystem},
		"system, in a request of somebody else": {ctx: AsSystem(as(models.HumanActorType, token)), kind: models.AuditActorSystem},
	} {
		t.Run(name, func(t *testing.T) {
			e := entryOf(t, tc.ctx, Event{Action: models.AuditUserLogin, Actor: tc.actor})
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
			e := entryOf(t, tc.ctx, Event{Action: models.AuditUserLogin, ProjectID: &project})
			if e.IP == nil || *e.IP != tc.want {
				t.Fatalf("IP = %v, want %s", e.IP, tc.want)
			}
		})
	}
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
