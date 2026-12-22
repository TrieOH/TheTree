package legal_documents

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	"IdentityX/errs"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func legalDoc(kind models.LegalDocumentKind, major, revision int) *models.LegalDocument {
	return &models.LegalDocument{
		ID: uuid.New(), Kind: kind, Version: models.LegalVersion{Major: major, Revision: revision},
		Languages: []models.LegalText{{Language: models.LegalPortuguese, ContentHash: "pt"}},
	}
}

// ticksFixture has terms at 2.1 (after 1.0 and 2.0) and a privacy policy at
// 1.0, in the platform's scope.
func ticksFixture(t *testing.T, required bool) (*Operations, ports.LegalRepo, ports.PlatformRolesRepo) {
	t.Helper()
	ctrl := mock.NewMockController(t)
	repo := mock.Mock[ports.LegalRepo](ctrl)
	roles := mock.Mock[ports.PlatformRolesRepo](ctrl)
	var platform *uuid.UUID
	for _, doc := range []*models.LegalDocument{
		legalDoc(models.LegalTerms, 1, 0), legalDoc(models.LegalTerms, 2, 0), legalDoc(models.LegalTerms, 2, 1), legalDoc(models.LegalPrivacyPolicy, 1, 0),
	} {
		_ = mock.When(repo.GetVersion(mock.AnyContext(), mock.Equal(doc.Kind), mock.Equal(platform), mock.Equal(doc.Version))).ThenReturn(doc, nil)
	}
	_ = mock.When(repo.GetVersion(mock.AnyContext(), mock.Any[models.LegalDocumentKind](), mock.Equal(platform), mock.Any[models.LegalVersion]())).
		ThenReturn(nil, database.ErrNotFound)
	_ = mock.When(repo.GetCurrent(mock.AnyContext(), mock.Equal(models.LegalTerms), mock.Equal(platform))).ThenReturn(legalDoc(models.LegalTerms, 2, 1), nil)
	_ = mock.When(repo.GetCurrent(mock.AnyContext(), mock.Equal(models.LegalPrivacyPolicy), mock.Equal(platform))).ThenReturn(legalDoc(models.LegalPrivacyPolicy, 1, 0), nil)
	return New(Deps{Legal: repo, PlatformRoles: roles, Required: required}), repo, roles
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
			ops, _, _ := ticksFixture(t, c.required)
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
	doc := legalDoc(models.LegalTerms, 1, 0)
	doc.Languages = append(doc.Languages, models.LegalText{Language: models.LegalEnglish, ContentHash: "en"})
	repo := mock.Mock[ports.LegalRepo](mock.NewMockController(t))
	_ = mock.When(repo.GetVersion(mock.AnyContext(), mock.Any[models.LegalDocumentKind](), mock.Any[*uuid.UUID](), mock.Any[models.LegalVersion]())).ThenReturn(doc, nil)
	_ = mock.When(repo.GetCurrent(mock.AnyContext(), mock.Any[models.LegalDocumentKind](), mock.Any[*uuid.UUID]())).ThenReturn(doc, nil)
	ops := New(Deps{Legal: repo})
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
	for _, required := range []bool{false, true} {
		ops, _, _ := ticksFixture(t, required)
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
	var platform *uuid.UUID
	account := &models.Actor{ID: uuid.New(), Type: models.HumanActorType}

	ops, repo, roles := ticksFixture(t, true)
	_ = mock.When(roles.GetRole(mock.AnyContext(), mock.Equal(account.ID))).ThenReturn(models.PlatformRole(""), database.ErrNotFound)
	_ = mock.When(repo.HasAcceptedMajor(mock.AnyContext(), mock.Equal(account.ID), mock.Equal(models.LegalTerms), mock.Equal(platform), mock.Equal(2))).ThenReturn(true, nil)
	_, err := ops.CheckTicks(context.Background(), nil, account, nil)
	required, ok := errors.AsType[*errs.LegalAcceptanceRequiredError](err)
	if !ok || !slices.Equal(required.Documents, []string{"privacy_policy"}) {
		t.Errorf("only what isn't accepted needs a tick, got %v", err)
	}

	superAdmin := &models.Actor{ID: uuid.New(), Type: models.HumanActorType}
	_ = mock.When(roles.GetRole(mock.AnyContext(), mock.Equal(superAdmin.ID))).ThenReturn(models.PlatformRoleSuperAdmin, nil)
	_, err = ops.CheckTicks(context.Background(), nil, superAdmin, nil)
	if err != nil {
		t.Errorf("a super admin never needs to accept: %v", err)
	}
	service := &models.Actor{ID: uuid.New(), Type: models.ServiceActorType}
	_, err = ops.CheckTicks(context.Background(), nil, service, nil)
	if err != nil {
		t.Errorf("a service never needs to accept: %v", err)
	}
}
