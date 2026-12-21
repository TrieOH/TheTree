// Package tos is the tos feature: its repo, handlers and operations. Build
// wires it.
//
// The repo persists the terms-of-service documents and their consent
// ledger; the handlers serve the versioned document (get/post/put) and the
// consent ledger (accept/list).
//
// The operations own the project terms-of-service concern: versioned
// documents, the consent ledger, registration gating, and the
// change-notification flow.
package tos

import (
	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
)

// noticePeriod is how long existing users are given between a ToS
// announcement and its effective date. 30 days is the notice period
// customary in the Brazilian consumer legal framework (CDC) and the safe
// harbour for the LGPD art. 9 §6 notification duty.
const noticePeriod = 30 * 24 * time.Hour

type Deps struct {
	Tos      ports.TosRepo
	Projects ports.ProjectRepo
	Actors   ports.ActorRepo
	Authz    *authz.Service
	Notifier ports.TosNotifier
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// authorizeAdmin gates a write on the authenticated actor holding an
// admin or owner role on the project; unknown projects surface as 404
// (CheckProject passes the project lookup through).
func (o *Operations) authorizeAdmin(ctx context.Context, projectID uuid.UUID) error {
	return o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
}

// requireActorInProject denies access to actors outside the project scope:
// project-scoped actors must belong to the given project, platform actors
// have no project and are never reachable through project routes.
func (o *Operations) requireActorInProject(ctx context.Context, actorID, projectID uuid.UUID) error {
	actor, err := o.Actors.GetByID(ctx, actorID)
	if err != nil {
		return err
	}
	if actor.ProjectID == nil || *actor.ProjectID != projectID {
		return errs.ErrActorNotInProject
	}
	return nil
}

// GetPlatformTos returns the platform's current terms. Public: frontends render
// the document on signup and notice pages without authenticating.
func (o *Operations) GetPlatformTos(ctx context.Context) (*models.TermsOfService, error) {
	tos, err := o.Tos.GetCurrent(ctx, nil)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.PlatformTos())
	return tos, nil
}

// GetProjectTos returns the project's current terms. Public: frontends render the
// document on signup and notice pages without authenticating. A project
// without terms (v0) surfaces as not-found.
func (o *Operations) GetProjectTos(ctx context.Context, projectID uuid.UUID) (*models.TermsOfService, error) {
	tos, err := o.Tos.GetCurrent(ctx, &projectID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.ProjectTos(projectID))
	return tos, nil
}

// PostProjectTos introduces a project's first terms (v1). This is the v0 → v1
// migration the service performs on a live product: every existing user is
// notified exactly like on any later update, they simply migrate from "no
// terms" to v1, and their silence until the effective date is consent by
// continued use. Creating when terms already exist is a conflict — use
// Update.
func (o *Operations) PostProjectTos(ctx context.Context, projectID uuid.UUID, content string) (*models.TermsOfService, error) {
	err := o.authorizeAdmin(ctx, projectID)
	if err != nil {
		return nil, err
	}
	err = validContent(content)
	if err != nil {
		return nil, err
	}

	_, err = o.Tos.GetCurrent(ctx, &projectID)
	switch {
	case err == nil:
		return nil, errs.ErrTosExists
	case !errors.Is(err, database.ErrNotFound):
		return nil, err
	}

	tos, err := o.Tos.Create(ctx, models.TermsOfService{
		ProjectID:   &projectID,
		Version:     1,
		Content:     content,
		EffectiveAt: time.Now().Add(noticePeriod),
	})
	if err != nil {
		return nil, err
	}

	err = o.notifyUsers(ctx, projectID, tos)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProjectTos(projectID))
	return tos, nil
}

// PutProjectTos replaces the content and bumps the version. Every human user of
// the project is notified of the specific change (LGPD art. 9 §6): the
// email carries the new content, the effective date, the continued-use
// clause, and the account-termination path for those who disagree.
func (o *Operations) PutProjectTos(ctx context.Context, projectID uuid.UUID, content string) (*models.TermsOfService, error) {
	err := o.authorizeAdmin(ctx, projectID)
	if err != nil {
		return nil, err
	}
	err = validContent(content)
	if err != nil {
		return nil, err
	}

	tos, err := o.Tos.Update(ctx, &projectID, content, time.Now().Add(noticePeriod))
	if err != nil {
		return nil, err
	}

	err = o.notifyUsers(ctx, projectID, tos)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.ProjectTos(projectID))
	return tos, nil
}

// PostPlatformTosAcceptance records the caller's acceptance of the platform's
// current terms.
func (o *Operations) PostPlatformTosAcceptance(ctx context.Context) (*models.TosAcceptanceWithActor, error) {
	acceptance, err := o.AcceptPlatform(ctx)
	if err != nil {
		return nil, err
	}
	return &models.TosAcceptanceWithActor{TosAcceptance: *acceptance}, nil
}

// AcceptPlatform records a platform actor's explicit clickwrap agreement to
// the current platform terms.
func (o *Operations) AcceptPlatform(ctx context.Context) (*models.TosAcceptance, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	actor, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	if actor.ProjectID != nil {
		return nil, errs.ErrActorNotInProject
	}

	tos, err := o.Tos.GetCurrent(ctx, nil)
	if err != nil {
		return nil, err
	}

	return o.Tos.RecordAcceptance(ctx, models.TosAcceptance{
		ActorID:     ident.Sub.ID,
		ProjectID:   nil,
		TosVersion:  tos.Version,
		ContentHash: contentHash(tos.Content),
		Source:      models.TosAcceptanceClickwrap,
	})
}

// ListPlatformTosAcceptances serves the platform consent ledger to platform admins.
func (o *Operations) ListPlatformTosAcceptances(ctx context.Context) ([]models.TosAcceptanceWithActor, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.Tos.ListAcceptances(ctx, nil)
}

// Accept records the caller's explicit agreement to the current version —
// the clickwrap path for existing users re-affirming after an update.
// Courts enforce clickwrap consent, not silence; the ledger row is the
// LGPD art. 8 §2 proof artifact. Accepting a version already accepted is
// idempotent.
// PostTosAcceptance records the caller's acceptance of the project's
// current terms, as the accept route answers it.
func (o *Operations) PostTosAcceptance(ctx context.Context, projectID uuid.UUID) (*models.TosAcceptanceWithActor, error) {
	acceptance, err := o.Accept(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return &models.TosAcceptanceWithActor{TosAcceptance: *acceptance}, nil
}

func (o *Operations) Accept(ctx context.Context, projectID uuid.UUID) (*models.TosAcceptance, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	err = o.requireActorInProject(ctx, ident.Sub.ID, projectID)
	if err != nil {
		return nil, err
	}

	tos, err := o.Tos.GetCurrent(ctx, &projectID)
	if err != nil {
		return nil, err
	}

	return o.Tos.RecordAcceptance(ctx, models.TosAcceptance{
		ActorID:     ident.Sub.ID,
		ProjectID:   &projectID,
		TosVersion:  tos.Version,
		ContentHash: contentHash(tos.Content),
		Source:      models.TosAcceptanceClickwrap,
	})
}

// ListTosAcceptances serves the consent ledger to project admins: who agreed
// to which version, when. This is the audit surface the burden of proof
// in LGPD art. 8 §2 demands.
func (o *Operations) ListTosAcceptances(ctx context.Context, projectID uuid.UUID) ([]models.TosAcceptanceWithActor, error) {
	err := o.authorizeAdmin(ctx, projectID)
	if err != nil {
		return nil, err
	}

	return o.Tos.ListAcceptances(ctx, &projectID)
}

// CurrentTos resolves the scope's current terms (projectID nil = platform);
// hasTos is false when none exist (v0). The registration flows gate on it.
func (o *Operations) CurrentTos(ctx context.Context, projectID *uuid.UUID) (tos *models.TermsOfService, hasTos bool, err error) {
	tos, err = o.Tos.GetCurrent(ctx, projectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return tos, tos != nil, nil
}

// BindRegistration records a freshly registered actor's acceptance of the
// current terms. The caller owns gating (rejecting the registration when
// the acceptance flag is missing); this only pins the ledger row. It is a
// no-op for scopes without terms.
func (o *Operations) BindRegistration(ctx context.Context, actorID uuid.UUID, projectID *uuid.UUID, tos *models.TermsOfService) error {
	if tos == nil {
		return nil
	}
	_, err := o.Tos.RecordAcceptance(ctx, models.TosAcceptance{
		ActorID:     actorID,
		ProjectID:   projectID,
		TosVersion:  tos.Version,
		ContentHash: contentHash(tos.Content),
		Source:      models.TosAcceptanceClickwrap,
	})
	return err
}

// StampUse records a continued-use acceptance: called on a successful
// login or token refresh, it pins the current version for the actor when the version has
// taken effect (past effective_at) and the actor has not accepted it yet.
// This turns the "continued use constitutes acceptance" clause from a
// legal fiction into a ledger row — weaker evidence than clickwrap, but
// documented, which is what LGPD art. 8 §2 asks for. No-ops when the
// scope has no terms, before the effective date, or when the actor
// already accepted the current version.
func (o *Operations) StampUse(ctx context.Context, actorID uuid.UUID, projectID *uuid.UUID) error {
	tos, hasTos, err := o.CurrentTos(ctx, projectID)
	if err != nil || !hasTos {
		return err
	}
	// The announced version is not binding until it takes effect; logins
	// inside the notice window stay in the old regime.
	if time.Now().Before(tos.EffectiveAt) {
		return nil
	}
	latest, err := o.Tos.LatestAcceptedVersion(ctx, actorID, projectID)
	if err != nil {
		return err
	}
	if latest >= tos.Version {
		return nil
	}
	_, err = o.Tos.RecordAcceptance(ctx, models.TosAcceptance{
		ActorID:     actorID,
		ProjectID:   projectID,
		TosVersion:  tos.Version,
		ContentHash: contentHash(tos.Content),
		Source:      models.TosAcceptanceContinuedUse,
	})
	return err
}

// notifyUsers enqueues the change-notification fan-out. A failure to
// enqueue fails the request loudly: an unannounced version bump would
// silently bind users who never got their LGPD notice.
func (o *Operations) notifyUsers(ctx context.Context, projectID uuid.UUID, tos *models.TermsOfService) error {
	project, err := o.Projects.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	return o.Notifier.NotifyUpdate(ctx, project, tos)
}

func validContent(content string) error {
	if len(content) == 0 {
		return errs.ErrTosEmpty
	}
	return nil
}

// contentHash pins the SHA-256 of the accepted content, so the consent
// row proves which document the actor agreed to even after the live
// document moves on to a newer version.
func contentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
