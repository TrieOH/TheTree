package tos

import (
	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"
)

// noticePeriod is how long existing users are given between a ToS
// announcement and its effective date. 30 days is the notice period
// customary in the Brazilian consumer legal framework (CDC) and the safe
// harbour for the LGPD art. 9 §6 notification duty.
const noticePeriod = 30 * 24 * time.Hour

// Notifier tells a project's users that its terms changed.
type Notifier interface {
	NotifyUpdate(ctx context.Context, project *models.Project, tos *models.TermsOfService) error
}

type Deps struct {
	DB       *sqlc.DB
	Authz    *authz.Service
	Notifier Notifier
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// GetPlatformTos returns the platform's current terms. Public: frontends render
// the document on signup and notice pages without authenticating.
func (o *Operations) GetPlatformTos(ctx context.Context) (*models.TermsOfService, error) {
	tos, err := o.DB.GetCurrentTos(ctx, nil)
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
	tos, err := o.DB.GetCurrentTos(ctx, &projectID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.ProjectTos(projectID))
	return tos, nil
}

// PostProjectTos introduces a project's first terms (v1). Existing users are
// notified just like on later updates, migrating from no terms to v1.
// Creating when terms already exist is a conflict — use PutProjectTos.
func (o *Operations) PostProjectTos(ctx context.Context, projectID uuid.UUID, content string) (*models.TermsOfService, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	err = validContent(content)
	if err != nil {
		return nil, err
	}

	_, err = o.DB.GetCurrentTos(ctx, &projectID)
	switch {
	case err == nil:
		return nil, errs.ErrTosExists
	case !errors.Is(err, database.ErrNotFound):
		return nil, err
	}

	tos, err := o.DB.InsertTos(ctx, sqlc.InsertTosParams{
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
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	err = validContent(content)
	if err != nil {
		return nil, err
	}

	tos, err := o.DB.UpdateTosBumpVersion(ctx, sqlc.UpdateTosBumpVersionParams{
		ProjectID:   &projectID,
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

// PostPlatformTosAcceptance records a platform actor's explicit clickwrap
// agreement to the platform's current terms.
func (o *Operations) PostPlatformTosAcceptance(ctx context.Context, caller *models.Identity) (*models.TosAcceptanceWithActor, error) {
	return o.accept(ctx, caller, nil)
}

// ListPlatformTosAcceptances serves the platform consent ledger to platform admins.
func (o *Operations) ListPlatformTosAcceptances(ctx context.Context) ([]models.TosAcceptanceWithActor, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListTosAcceptances(ctx, nil)
}

// PostTosAcceptance records the caller's explicit clickwrap agreement to the
// current version (LGPD art. 8 §2 proof artifact). Idempotent for a version
// already accepted. Only the project's own actors accept its terms: platform
// actors have no project.
func (o *Operations) PostTosAcceptance(ctx context.Context, caller *models.Identity, projectID uuid.UUID) (*models.TosAcceptanceWithActor, error) {
	return o.accept(ctx, caller, &projectID)
}

// accept records the caller's agreement to the current terms of a scope, a
// project or the platform (nil), which has to be their own.
func (o *Operations) accept(ctx context.Context, caller *models.Identity, projectID *uuid.UUID) (*models.TosAcceptanceWithActor, error) {
	actor, err := o.DB.GetActorByID(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	if (actor.ProjectID == nil) != (projectID == nil) || projectID != nil && *actor.ProjectID != *projectID {
		return nil, errs.ErrActorNotInProject
	}
	tos, err := o.DB.GetCurrentTos(ctx, projectID)
	if err != nil {
		return nil, err
	}
	acceptance, err := o.record(ctx, actor.ID, tos, models.TosAcceptanceClickwrap)
	if err != nil {
		return nil, err
	}
	return &models.TosAcceptanceWithActor{TosAcceptance: *acceptance}, nil
}

func (o *Operations) record(ctx context.Context, actorID uuid.UUID, tos *models.TermsOfService, source string) (*models.TosAcceptance, error) {
	return o.DB.InsertTosAcceptance(ctx, sqlc.InsertTosAcceptanceParams{
		ActorID:     actorID,
		ProjectID:   tos.ProjectID,
		TosVersion:  tos.Version,
		ContentHash: contentHash(tos.Content),
		Source:      source,
	})
}

// ListTosAcceptances serves the consent ledger to project admins: who agreed
// to which version, when. This is the audit surface the burden of proof
// in LGPD art. 8 §2 demands.
func (o *Operations) ListTosAcceptances(ctx context.Context, projectID uuid.UUID) ([]models.TosAcceptanceWithActor, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.DB.ListTosAcceptances(ctx, &projectID)
}

// CurrentTos resolves the scope's current terms (projectID nil = platform);
// hasTos is false when none exist (v0). The registration flows gate on it.
func (o *Operations) CurrentTos(ctx context.Context, projectID *uuid.UUID) (tos *models.TermsOfService, hasTos bool, err error) {
	tos, err = o.DB.GetCurrentTos(ctx, projectID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, false, nil
	}
	return tos, err == nil, err
}

// BindRegistration records a freshly registered actor's acceptance of the
// current terms. The caller owns gating (rejecting the registration when
// the acceptance flag is missing); this only pins the ledger row. It is a
// no-op for scopes without terms.
func (o *Operations) BindRegistration(ctx context.Context, actorID uuid.UUID, tos *models.TermsOfService) error {
	if tos == nil {
		return nil
	}
	_, err := o.record(ctx, actorID, tos, models.TosAcceptanceClickwrap)
	return err
}

// StampUse records that an actor signing in or refreshing keeps using its
// project, or the platform (see stampUse). The use happened either way, so a failure is only
// logged and never blocks the sign-in.
func (o *Operations) StampUse(ctx context.Context, actor *models.Actor) {
	err := o.stampUse(ctx, actor.ID, actor.ProjectID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to stamp tos continued-use acceptance",
			slog.String("actor_id", actor.ID.String()),
			slog.Any("project_id", actor.ProjectID),
			telemetry.Err(err),
		)
	}
}

// stampUse records a continued-use acceptance: it pins the current version for
// the actor when the version has taken effect (past effective_at) and the
// actor has not accepted it yet.
// This turns the "continued use constitutes acceptance" clause from a
// legal fiction into a ledger row — weaker evidence than clickwrap, but
// documented, which is what LGPD art. 8 §2 asks for. No-ops when the
// scope has no terms, before the effective date, or when the actor
// already accepted the current version.
func (o *Operations) stampUse(ctx context.Context, actorID uuid.UUID, projectID *uuid.UUID) error {
	tos, hasTos, err := o.CurrentTos(ctx, projectID)
	if err != nil || !hasTos {
		return err
	}
	// The announced version is not binding until it takes effect; logins
	// inside the notice window stay in the old regime.
	if time.Now().Before(tos.EffectiveAt) {
		return nil
	}
	latest, err := o.DB.GetLatestAcceptedTosVersion(ctx, sqlc.GetLatestAcceptedTosVersionParams{ActorID: actorID, ProjectID: projectID})
	if err != nil {
		return err
	}
	if latest >= tos.Version {
		return nil
	}
	_, err = o.record(ctx, actorID, tos, models.TosAcceptanceContinuedUse)
	return err
}

// notifyUsers enqueues the change-notification fan-out. A failure to
// enqueue fails the request loudly: an unannounced version bump would
// silently bind users who never got their LGPD notice.
func (o *Operations) notifyUsers(ctx context.Context, projectID uuid.UUID, tos *models.TermsOfService) error {
	project, err := o.DB.GetProjectByID(ctx, projectID)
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
