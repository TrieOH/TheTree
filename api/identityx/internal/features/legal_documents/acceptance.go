package legal_documents

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"errors"
	"slices"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

// CheckTicks validates the ticks a sign-up or a first password sent, and
// returns the versions to record. actor is nil for a sign-up.
//
// A ticked version must exist and be of the current major: an older major is
// refused, an older revision is recorded as shown. An unticked box counts as
// not sent. When acceptance is Required, every current document the actor has
// not accepted needs a tick; nothing is asked of a super admin.
func (o *Operations) CheckTicks(ctx context.Context, projectID *uuid.UUID, actor *models.Actor, ticks []models.DocumentTick) ([]models.ReadLegalDocument, error) {
	accepted := make([]models.ReadLegalDocument, 0, len(ticks))
	seen := make(map[models.LegalDocumentKind]bool, len(ticks))
	ticked := make(map[models.LegalDocumentKind]bool, len(ticks))
	for _, tick := range ticks {
		if seen[tick.Document] {
			return nil, errs.ErrDuplicateDocumentTick
		}
		seen[tick.Document] = true
		// The project agreement isn't asked for here, and ticking it isn't
		// part of having an account.
		if !slices.Contains(models.UserLegalDocuments, tick.Document) {
			return nil, errs.ErrInvalidLegalDocumentKind
		}
		if !tick.Accepted {
			continue
		}
		doc, err := o.acceptable(ctx, tick.Document, projectID, tick.Version, tick.Language)
		if err != nil {
			return nil, err
		}
		ticked[tick.Document] = true
		accepted = append(accepted, *doc)
	}
	if !o.Required {
		return accepted, nil
	}

	missing, err := o.unaccepted(ctx, projectID, actor, ticked)
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		return nil, &errs.LegalAcceptanceRequiredError{Documents: missing}
	}
	return accepted, nil
}

// unaccepted lists the published documents that are neither ticked now nor
// accepted before.
func (o *Operations) unaccepted(ctx context.Context, projectID *uuid.UUID, actor *models.Actor, ticked map[models.LegalDocumentKind]bool) ([]string, error) {
	if actor != nil {
		exempt, err := o.exempt(ctx, actor)
		if err != nil || exempt {
			return nil, err
		}
	}
	var missing []string
	for _, kind := range models.UserLegalDocuments {
		if ticked[kind] {
			continue
		}
		current, err := o.currentOrNone(ctx, kind, projectID)
		if err != nil {
			return nil, err
		}
		if current == nil {
			continue
		}
		if actor != nil {
			done, err := o.DB.HasAcceptedLegalMajor(ctx, sqlc.HasAcceptedLegalMajorParams{ActorID: actor.ID, Kind: string(kind), ProjectID: projectID, Major: current.Version.Major})
			if err != nil {
				return nil, err
			}
			if done {
				continue
			}
		}
		missing = append(missing, string(kind))
	}
	return missing, nil
}

// exempt reports whether the actor never needs to accept: services, machines
// and super admins.
func (o *Operations) exempt(ctx context.Context, actor *models.Actor) (bool, error) {
	if actor.Type != models.HumanActorType {
		return true, nil
	}
	if actor.ProjectID != nil {
		return false, nil
	}
	role, err := o.DB.GetPlatformRoleByActor(ctx, actor.ID)
	if errors.Is(err, database.ErrNotFound) {
		return false, nil
	}
	return role == models.PlatformRoleSuperAdmin, err
}

// acceptable returns the version, as read in the language, when it can still
// be accepted. No language is Portuguese.
func (o *Operations) acceptable(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, version string, language models.LegalLanguage) (*models.ReadLegalDocument, error) {
	doc, err := o.find(ctx, kind, projectID, version)
	if err != nil {
		return nil, err
	}
	current, err := o.DB.GetCurrentLegalDocument(ctx, sqlc.GetCurrentLegalDocumentParams{Kind: kind, ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	if doc.Version.Major != current.Version.Major {
		return nil, &errs.LegalVersionOutdatedError{Document: string(kind), CurrentVersion: current.Version.String()}
	}
	read, ok := doc.In(language)
	if !ok {
		return nil, errs.ErrLegalLanguageUnavailable
	}
	return &models.ReadLegalDocument{LegalDocument: *doc, Read: read}, nil
}

// RecordAcceptances stores that the actor accepted the versions CheckTicks
// returned. Call it in the transaction that creates the account or sets its
// password, so neither exists without the other, and ObserveAcceptances once
// that commits. It returns the versions that weren't on record yet.
func (o *Operations) RecordAcceptances(ctx context.Context, actor *models.Actor, docs []models.ReadLegalDocument, source models.LegalAcceptanceSource) ([]models.ReadLegalDocument, error) {
	client := clientinfo.From(ctx, actor.ProjectID)
	var emailHash *string
	if actor.Email != nil {
		emailHash = new(o.Hasher.Email(*actor.Email))
	}
	recorded := make([]models.ReadLegalDocument, 0, len(docs))
	for _, doc := range docs {
		n, err := o.DB.InsertLegalAcceptance(ctx, sqlc.InsertLegalAcceptanceParams{
			ActorID:     actor.ID,
			DocumentID:  doc.ID,
			Language:    doc.Read.Language,
			ContentHash: doc.Read.ContentHash,
			Source:      source,
			Ip:          client.IP,
			UserAgent:   client.UserAgent,
			EmailHash:   emailHash,
		})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			recorded = append(recorded, doc)
		}
	}
	return recorded, nil
}

// ObserveAcceptances writes the audit entries of recorded acceptances.
func (o *Operations) ObserveAcceptances(ctx context.Context, actor *models.Actor, docs []models.ReadLegalDocument) {
	for _, doc := range docs {
		event := audit.ByUser(models.AuditLegalDocumentAccepted, actor)
		event.Target = &doc.ID
		event.After = audit.Fields{"kind": doc.Kind, "version": doc.Version.String(), "language": doc.Read.Language}
		o.Audit.Observe(ctx, event)
	}
}

// Disown stops counting what was accepted on the account, in the caller's
// transaction. An account registered with an email nobody proved goes to
// whoever proves it (ADR-0027), and they accepted nothing yet.
func (o *Operations) Disown(ctx context.Context, actorID uuid.UUID) error {
	return o.DB.DisownLegalAcceptances(ctx, actorID)
}

// AcceptPlatformLegalDocument records that the signed-in platform human
// accepts the version shown to them.
func (o *Operations) AcceptPlatformLegalDocument(ctx context.Context, caller *models.Identity, kind models.LegalDocumentKind, version string, language *models.LegalLanguage) (*models.LegalAcceptance, error) {
	return o.accept(ctx, caller, kind, nil, version, orPortuguese(language))
}

// AcceptProjectLegalDocument records that the signed-in user of the project
// accepts the version shown to them.
func (o *Operations) AcceptProjectLegalDocument(ctx context.Context, caller *models.Identity, projectID uuid.UUID, kind models.LegalDocumentKind, version string, language *models.LegalLanguage) (*models.LegalAcceptance, error) {
	return o.accept(ctx, caller, kind, &projectID, version, orPortuguese(language))
}

// orPortuguese is the language a request names, or the default.
func orPortuguese(language *models.LegalLanguage) models.LegalLanguage {
	if language == nil {
		return models.LegalPortuguese
	}
	return *language
}

// accept answers the first record when the version was already accepted.
func (o *Operations) accept(ctx context.Context, caller *models.Identity, kind models.LegalDocumentKind, projectID *uuid.UUID, version string, language models.LegalLanguage) (*models.LegalAcceptance, error) {
	if caller.Sub.Type != models.HumanActorType || caller.Cred.Type != models.TokenCredentialType {
		return nil, errs.ErrHumanOnly
	}
	actor, err := o.DB.GetActorByID(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	if !sameScope(actor.ProjectID, projectID) {
		return nil, errs.ErrActorNotInProject
	}
	doc, err := o.acceptable(ctx, kind, projectID, version, language)
	if err != nil {
		return nil, err
	}
	recorded, err := o.RecordAcceptances(ctx, actor, []models.ReadLegalDocument{*doc}, models.LegalAcceptedSignedIn)
	if err != nil {
		return nil, err
	}
	o.ObserveAcceptances(ctx, actor, recorded)
	if kind == models.LegalProjectAgreement {
		o.Verification.RefreshOwned(ctx, actor.ID)
	}
	return o.DB.GetLegalAcceptance(ctx, sqlc.GetLegalAcceptanceParams{ActorID: actor.ID, DocumentID: doc.ID})
}

func sameScope(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// ListPlatformLegalAcceptances lists who accepted the platform's document,
// for platform admins.
func (o *Operations) ListPlatformLegalAcceptances(ctx context.Context, kind models.LegalDocumentKind) ([]models.LegalAcceptance, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	err = checkKind(kind, nil)
	if err != nil {
		return nil, err
	}
	return o.DB.ListLegalAcceptances(ctx, sqlc.ListLegalAcceptancesParams{Kind: kind})
}

// ListProjectLegalAcceptances lists who accepted the project's document, for
// its owner and admins.
func (o *Operations) ListProjectLegalAcceptances(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) ([]models.LegalAcceptance, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	err = checkKind(kind, &projectID)
	if err != nil {
		return nil, err
	}
	return o.DB.ListLegalAcceptances(ctx, sqlc.ListLegalAcceptancesParams{Kind: kind, ProjectID: &projectID})
}
