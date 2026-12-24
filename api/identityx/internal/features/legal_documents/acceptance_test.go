package legal_documents

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

// ticksFixture has terms at 2.1 (after 1.0 and 2.0) and a privacy policy at
// 1.0, in the platform's scope.
func ticksFixture(t *testing.T, required bool) (*Operations, *testseed.World) {
	t.Helper()
	w := testseed.New(t)
	for _, doc := range []sqlc.InsertLegalDocumentParams{
		{Kind: models.LegalTerms, Major: 1}, {Kind: models.LegalTerms, Major: 2}, {Kind: models.LegalTerms, Major: 2, Revision: 1}, {Kind: models.LegalPrivacyPolicy, Major: 1},
	} {
		doc.Change, doc.Summary, doc.Content, doc.ContentHash = models.LegalMajor, "Changed.", "Text", "hash"
		_, err := w.DB.InsertLegalDocument(t.Context(), doc)
		if err != nil {
			t.Fatalf("publish: %v", err)
		}
	}
	return New(Deps{DB: w.DB, Authz: w.Authz, Hasher: testseed.Hasher, Required: required}), w
}

func tick(kind models.LegalDocumentKind, version string) models.DocumentTick {
	return models.DocumentTick{Document: kind, Version: version, Accepted: true}
}

func versionsOf(docs []models.ReadLegalDocument) []string {
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, string(d.Kind)+" "+d.Version.String())
	}
	return out
}

func TestCheckTicksOnSignUp(t *testing.T) {
	unticked := models.DocumentTick{Document: models.LegalTerms, Version: "2.1"}
	both := []models.DocumentTick{tick(models.LegalTerms, "2.1"), tick(models.LegalPrivacyPolicy, "1.0")}
	for name, c := range map[string]struct {
		required bool
		ticks    []models.DocumentTick
		want     []string
		missing  []string
	}{
		"off, nothing sent":    {false, nil, nil, nil},
		"off, unticked":        {false, []models.DocumentTick{unticked}, nil, nil},
		"off, one ticked":      {false, both[:1], []string{"terms 2.1"}, nil},
		"on, both ticked":      {true, both, []string{"terms 2.1", "privacy_policy 1.0"}, nil},
		"on, nothing sent":     {true, nil, nil, []string{"terms", "privacy_policy"}},
		"on, one missing":      {true, both[:1], nil, []string{"privacy_policy"}},
		"on, one unticked":     {true, []models.DocumentTick{unticked, both[1]}, nil, []string{"terms"}},
		"stale revision is ok": {true, []models.DocumentTick{tick(models.LegalTerms, "2.0"), both[1]}, []string{"terms 2.0", "privacy_policy 1.0"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			ops, _ := ticksFixture(t, c.required)
			docs, err := ops.CheckTicks(context.Background(), nil, nil, c.ticks)
			if c.missing != nil {
				required, ok := errors.AsType[*errs.LegalAcceptanceRequiredError](err)
				if !ok || !slices.Equal(required.Documents, c.missing) {
					t.Fatalf("got %v, want %v missing", err, c.missing)
				}
				return
			}
			if err != nil || !slices.Equal(versionsOf(docs), c.want) {
				t.Fatalf("got %v, %v; want %v", versionsOf(docs), err, c.want)
			}
		})
	}
}

// The record is of the text that was read, in Portuguese unless it's said.
func TestCheckTicksInALanguage(t *testing.T) {
	w := testseed.New(t)
	err := w.Tx.WithinTx(t.Context(), func(ctx context.Context) error {
		doc, err := w.DB.InsertLegalDocument(ctx, sqlc.InsertLegalDocumentParams{
			Kind: models.LegalTerms, Major: 1, Change: models.LegalMajor, Summary: "Primeira.", Content: "Texto", ContentHash: "pt",
		})
		if err != nil {
			return err
		}
		return w.DB.InsertLegalTranslation(ctx, sqlc.InsertLegalTranslationParams{
			DocumentID: doc.ID, Language: models.LegalEnglish, Summary: "First.", Content: "Text", ContentHash: "en",
		})
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	ops := New(Deps{DB: w.DB})
	for language, want := range map[models.LegalLanguage]string{"": "pt", models.LegalPortuguese: "pt", models.LegalEnglish: "en"} {
		sent := tick(models.LegalTerms, "1.0")
		sent.Language = language
		docs, err := ops.CheckTicks(t.Context(), nil, nil, []models.DocumentTick{sent})
		if err != nil || len(docs) != 1 || docs[0].Read.ContentHash != want {
			t.Errorf("%q: got %+v, %v", language, docs, err)
		}
	}
	for _, language := range []models.LegalLanguage{"fr", "EN", "pt-BR"} {
		sent := tick(models.LegalTerms, "1.0")
		sent.Language = language
		_, err := ops.CheckTicks(t.Context(), nil, nil, []models.DocumentTick{sent})
		if !errors.Is(err, errs.ErrLegalLanguageUnavailable) {
			t.Errorf("%q: got %v", language, err)
		}
	}
}

// A tick that is sent is checked with the switch on or off.
func TestCheckTicksRefusesABadTick(t *testing.T) {
	ops, _ := ticksFixture(t, false)
	for _, required := range []bool{false, true} {
		ops.Required = required
		check := func(ticks ...models.DocumentTick) error {
			_, err := ops.CheckTicks(context.Background(), nil, nil, ticks)
			return err
		}
		outdated, ok := errors.AsType[*errs.LegalVersionOutdatedError](check(tick(models.LegalTerms, "1.0")))
		if !ok || outdated.CurrentVersion != "2.1" || outdated.Document != "terms" {
			t.Errorf("a stale major: got %+v", outdated)
		}
		for name, c := range map[string]struct{ got, want error }{
			"unpublished version": {check(tick(models.LegalTerms, "2.7")), database.ErrNotFound},
			"unreadable version":  {check(tick(models.LegalTerms, "two")), errs.ErrInvalidLegalVersion},
			"unknown document":    {check(tick("cookies", "1.0")), errs.ErrInvalidLegalDocumentKind},
			"same document twice": {check(tick(models.LegalTerms, "2.1"), tick(models.LegalTerms, "2.1")), errs.ErrDuplicateDocumentTick},
		} {
			if !errors.Is(c.got, c.want) {
				t.Errorf("required=%v, %s: got %v, want %v", required, name, c.got, c.want)
			}
		}
	}
}

func TestCheckTicksOfAnAccount(t *testing.T) {
	ops, w := ticksFixture(t, true)
	account := w.Actor("account@example.com")
	_, err := ops.RecordAcceptances(t.Context(), account, mustCheck(t, ops, tick(models.LegalTerms, "2.0"), tick(models.LegalPrivacyPolicy, "1.0"))[:1], models.LegalAcceptedAtSignUp)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ops.CheckTicks(t.Context(), nil, account, nil)
	required, ok := errors.AsType[*errs.LegalAcceptanceRequiredError](err)
	if !ok || !slices.Equal(required.Documents, []string{"privacy_policy"}) {
		t.Errorf("only what isn't accepted needs a tick, got %v", err)
	}

	superAdmin := w.Actor("admin@example.com")
	w.PlatformRole(superAdmin, models.PlatformRoleSuperAdmin)
	_, err = ops.CheckTicks(t.Context(), nil, superAdmin, nil)
	if err != nil {
		t.Errorf("a super admin never needs to accept: %v", err)
	}
	service := &models.Actor{ID: uuid.New(), Type: models.ServiceActorType}
	_, err = ops.CheckTicks(t.Context(), nil, service, nil)
	if err != nil {
		t.Errorf("a service never needs to accept: %v", err)
	}
}

func mustCheck(t *testing.T, ops *Operations, ticks ...models.DocumentTick) []models.ReadLegalDocument {
	t.Helper()
	docs, err := ops.CheckTicks(t.Context(), nil, nil, ticks)
	if err != nil {
		t.Fatal(err)
	}
	return docs
}
