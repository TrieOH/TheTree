// Package authn is the authn feature: its repo, handlers and operations.
// Build wires it.
package authn

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/sessiongate"
	"IdentityX/internal/setup"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"lib/crypto"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Operations owns the session and account lifecycle: password login,
// registration, refresh, logout, setup, JWKS, and the verify/reset email
// flows. OAuth login lives in the oauth_providers module — authn crosses
// its Connect/Callback interface and touches no OAuth state itself.
type Deps struct {
	Actors        ports.ActorRepo
	Projects      ports.ProjectRepo
	Orgs          ports.OrganizationRepo
	PlatformRoles ports.PlatformRolesRepo
	EmailChanges  ports.EmailChangeRepo
	// Tokens owns the token lifecycle (verify/mint/rotate/revoke); login,
	// refresh, logout cross it instead of touching keys, blacklist, or
	// token claims directly.
	Tokens *tokens.Manager
	// ActionTokens owns the single-use action-token lifecycle; verify and
	// reset links are redeemed through it instead of touching the HMAC
	// secret or the anti-replay repo directly.
	ActionTokens *tokens.ActionTokenManager
	EmailSender  ports.EmailSender
	// Legal owns the legal documents and who accepted them; registration
	// and set-password check and record their ticks through it.
	Legal *legal_documents.Operations
	// Gate refuses sign-ins and sign-ups to the banned, and to a closed
	// project. Nil lets everybody through.
	Gate *sessiongate.Gate
	// Invitations backfills pending invitation notifications when a platform
	// actor verifies their email. Optional (nil-safe in unit tests).
	Invitations ports.InvitationBackfiller
	// SetupState says whether setup has completed; the setup routes read
	// it and PostSetup closes it.
	SetupState *setup.State
	Audit      *audit.Log
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
	// Now overrides time.Now when non-nil (used in tests).
	Now func() time.Time
	// DisableLoginLimit lets any number of logins fail (DISABLE_RATE_LIMIT).
	DisableLoginLimit bool
}

type Operations struct {
	Deps

	logins *loginLimit
}

func New(d Deps) *Operations { return &Operations{Deps: d, logins: newLoginLimit()} }

func (o *Operations) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

const emailChangeTokenBytes = 32

// GenerateEmailChangeToken mints a cryptographically random 32-byte URL-safe
// token and its hex-encoded SHA-256 hash. Only the hash is persisted.
func GenerateEmailChangeToken() (raw, hash string, err error) {
	buf := make([]byte, emailChangeTokenBytes)
	_, err = rand.Read(buf)
	if err != nil {
		return "", "", fmt.Errorf("generate email change token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashEmailChangeToken(raw), nil
}

// HashEmailChangeToken returns the hex-encoded SHA-256 digest of a raw
// email-change confirmation token.
func HashEmailChangeToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// GetJWKS publishes the project's public signing keys, the keys of a JWKS
// document. The tokens module owns key policy: scope validation and the key
// read live there, not here.
func (o *Operations) GetJWKS(ctx context.Context, projectID *uuid.UUID) (*[]map[string]any, error) {
	keys, err := o.Tokens.JWKS(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return &keys, nil
}

// GetIntrospect answers who the caller is: the identity the request
// authenticated as, whether it has a password, and whether a legal document
// holds it back. Both come from the credential for free; only a token minted
// while the account had no password, or whose legal deadline passed, reads
// the account again, so what was done since (on another device) shows.
func (o *Operations) GetIntrospect(ctx context.Context) (*models.Identity, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	out := *ident
	if out.NeedsPasswordSetup() {
		actor, err := o.Actors.GetByID(ctx, out.Sub.ID)
		if err != nil {
			return nil, err
		}
		out.HasPassword = actor.PasswordHash != nil
		out.PasswordSetupRequired = !out.HasPassword
	}
	if out.LegalAcceptanceOverdue(o.now()) {
		err = o.Legal.CheckAccess(ctx, out.Sub.ID)
		_, overdue := errors.AsType[*errs.LegalAcceptanceOverdueError](err)
		if err != nil && !overdue {
			return nil, err
		}
		out.LegalAcceptanceRequired = overdue
	}
	return &out, nil
}

// PostSetPassword sets the first password of the authenticated human's
// account when it has none (OAuth-only), which lifts the password-setup
// gate. The request's own session ends and a fresh pair, minted without the
// password_setup_required claim, replaces it; other sessions keep working
// (the gate re-reads the actor for a flagged token) and lose the claim on
// their next refresh. An account with a password is refused: that is
// change-password's job, which proves the current one.
//
// It's also where an account made by a social login accepts the scope's legal
// documents: the acceptances commit with the password.
func (o *Operations) PostSetPassword(ctx context.Context, in models.SetPasswordInput) (*models.UserTokensOutput, error) {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return nil, err
	}
	if actor.PasswordHash != nil {
		return nil, errs.ErrPasswordAlreadySet
	}
	docs, err := o.Legal.CheckTicks(ctx, actor.ProjectID, actor, in.Documents)
	if err != nil {
		return nil, err
	}
	hashed, err := crypto.Hash(in.Password, crypto.Default)
	if err != nil {
		return nil, err
	}
	accessToken, _ := models.RequireAccessToken(ctx)
	var out *models.UserTokensOutput
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		set, err := o.Actors.SetPasswordHashIfUnset(ctx, actor.ID, hashed)
		if err != nil {
			return err
		}
		if !set {
			return errs.ErrPasswordAlreadySet
		}
		docs, err = o.Legal.RecordAcceptances(ctx, actor, docs, models.LegalAcceptedAtSetPassword)
		if err != nil {
			return err
		}
		if accessToken != "" {
			err = o.Tokens.Revoke(ctx, accessToken)
			if err != nil {
				return err
			}
		}
		actor.PasswordHash = &hashed
		out, err = o.Tokens.Mint(ctx, actor)
		return err
	})
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserPasswordSet, actor))
	o.Legal.ObserveAcceptances(ctx, actor, docs)
	return out, nil
}

// PostLogin signs a human in with their password. Failed logins are held back
// per address and per account (loginLimit).
func (o *Operations) PostLogin(ctx context.Context, in models.IDXLoginInput) (*models.UserTokensOutput, error) {
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))

	if in.ProjectID != nil {
		_, err := o.Projects.GetByID(ctx, *in.ProjectID)
		if err != nil {
			return nil, err
		}
	}
	if o.DisableLoginLimit {
		return o.login(ctx, in)
	}

	acc, client := account{email: in.Email}, clientinfo.LimitKey(ctx, in.ProjectID)
	if in.ProjectID != nil {
		acc.project = *in.ProjectID
	}
	done, err := o.logins.admit(ctx, client, acc)
	if errors.Is(err, httpserver.ErrRateLimited) && o.Audit != nil && o.logins.report(client, acc) {
		// Not before answering: looking the account up would slow the refusal
		// down, and by how much would tell whether it exists.
		go o.recordRefusedLogin(context.WithoutCancel(ctx), in)
	}
	if err != nil {
		return nil, err
	}
	tokens, err := o.login(ctx, in)
	done(err)
	return tokens, err
}

// login is PostLogin without the limit, and records the login or the wrong
// password. in.Email is already normalized.
func (o *Operations) login(ctx context.Context, in models.IDXLoginInput) (*models.UserTokensOutput, error) {
	actor, err := o.Actors.GetByEmail(ctx, in.Email, in.ProjectID)
	if errors.Is(err, database.ErrNotFound) {
		o.Audit.Observe(ctx, failedLogin(nil, in.ProjectID))
		return nil, errs.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	tokens, err := o.passwordLogin(ctx, actor, in)
	if errors.Is(err, errs.ErrInvalidCredentials) {
		o.Audit.Observe(ctx, failedLogin(&actor.ID, in.ProjectID))
	}
	if _, banned := errors.AsType[*errs.AccountBannedError](err); banned {
		event := failedLogin(&actor.ID, in.ProjectID)
		event.After["reason"] = "banned"
		o.Audit.Observe(ctx, event)
	}
	if err != nil {
		return nil, err
	}
	event := audit.ByUser(models.AuditUserLogin, actor)
	event.After = audit.Fields{"method": models.PasswordAuthMethod}
	o.Audit.Observe(ctx, event)
	return tokens, nil
}

// failedLogin is a refused password login. It names the account, not an
// actor: whoever tried didn't prove who they are. The email typed isn't
// kept, since for an unknown one it may be anything, even a password.
func failedLogin(accountID, projectID *uuid.UUID) audit.Event {
	return audit.Event{
		Action:    models.AuditUserLogin,
		Target:    accountID,
		ProjectID: projectID,
		Failed:    true,
		After:     audit.Fields{"method": models.PasswordAuthMethod},
	}
}

// recordRefusedLogin records a login the limit refused, as a failed login of
// the account it named, if there is one.
func (o *Operations) recordRefusedLogin(ctx context.Context, in models.IDXLoginInput) {
	lookup, cancel := context.WithTimeout(ctx, refusedLookupTimeout)
	defer cancel()
	var accountID *uuid.UUID
	actor, err := o.Actors.GetByEmail(lookup, in.Email, in.ProjectID)
	if err == nil {
		accountID = &actor.ID
	} else if !errors.Is(err, database.ErrNotFound) {
		telemetry.Log().WarnContext(ctx, "refused login recorded without its account", telemetry.Err(err))
	}
	event := failedLogin(accountID, in.ProjectID)
	event.After["reason"] = "rate_limited"
	o.Audit.Observe(ctx, event)
}

func (o *Operations) passwordLogin(ctx context.Context, actor *models.Actor, in models.IDXLoginInput) (*models.UserTokensOutput, error) {
	var err error
	if actor.PasswordHash == nil {
		return nil, errs.ErrInvalidCredentials
	}
	err = crypto.Verify(in.Password, *actor.PasswordHash)
	if err != nil {
		return nil, errs.ErrInvalidCredentials
	}
	if actor.DeactivatedAt != nil && time.Since(*actor.DeactivatedAt) >= models.AccountDeactivationGraceWindow {
		return nil, errs.ErrInvalidCredentials
	}
	// Before the login brings a deactivated account back.
	err = o.Gate.CheckSession(ctx, actor)
	if err != nil {
		return nil, err
	}
	if actor.DeactivatedAt != nil {
		err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
			err := o.Actors.Reactivate(ctx, actor.ID)
			if err != nil {
				return err
			}
			if actor.ProjectID == nil {
				return o.Projects.ReactivatePersonalByOwner(ctx, actor.ID)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		actor.DeactivatedAt = nil
		// Its personal projects came back to the directory with it.
		httpcache.Purge(ctx, cachetags.Profile(actor.ID), cachetags.ProfilesByHandle, cachetags.Directory)
		o.Audit.Observe(ctx, audit.ByUser(models.AuditUserReactivated, actor))
	}
	o.rehash(ctx, actor, in.Password)
	err = o.Actors.UpdateLastLoginAt(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	return o.Tokens.Mint(ctx, actor)
}

// rehash moves a password hashed with older parameters to crypto.Default,
// now that the login proved it right. A failure must not block the login:
// log it, and the next login tries again.
func (o *Operations) rehash(ctx context.Context, actor *models.Actor, password string) {
	if !crypto.NeedsRehash(*actor.PasswordHash, crypto.Default) {
		return
	}
	hashed, err := crypto.Hash(password, crypto.Default)
	if err == nil {
		err = o.Actors.UpdatePasswordHash(ctx, actor.ID, hashed)
	}
	if err != nil {
		telemetry.Log().WarnContext(ctx, "failed to rehash a password with the current parameters",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
}

// PostLogout ends the session of the access token the request
// authenticated with: the tokens module blacklists it, and the refresh token
// minted with it stops working too.
func (o *Operations) PostLogout(ctx context.Context) error {
	accessToken, err := models.RequireAccessToken(ctx)
	if err != nil {
		return err
	}
	err = o.Tokens.Revoke(ctx, accessToken)
	if err != nil {
		return err
	}
	ident, err := models.RequireIdentity(ctx)
	if err == nil {
		o.Audit.Observe(ctx, audit.Event{Action: models.AuditUserLogout, Target: &ident.Sub.ID, ProjectID: ident.Sub.ProjectID})
	}
	return nil
}

// PostLogoutAll revokes every active session (access and refresh tokens)
// belonging to the authenticated human actor across all devices. Works for
// both platform and project-scoped actors; service/machine actors are refused.
func (o *Operations) PostLogoutAll(ctx context.Context) error {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return err
	}
	err = o.Tokens.EndSessions(ctx, actor, "logout_all")
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserLogoutAll, actor))
	return nil
}

// requireHumanCaller loads the authenticated actor and refuses anything but
// a human, checking both the token claim and the stored actor type.
func (o *Operations) requireHumanCaller(ctx context.Context) (*models.Actor, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if ident.Sub.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}
	actor, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	if actor.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}
	return actor, nil
}

// PostChangePassword verifies the authenticated human actor's current
// password, replaces it with the new password, and revokes all active
// sessions in one transaction. Accounts without a password set (OAuth-only)
// are refused with ErrNoPasswordSet.
func (o *Operations) PostChangePassword(ctx context.Context, in models.ChangePasswordInput) error {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return err
	}
	if actor.PasswordHash == nil {
		return errs.ErrNoPasswordSet
	}
	event := audit.ByUser(models.AuditUserPasswordChanged, actor)
	err = crypto.Verify(in.CurrentPassword, *actor.PasswordHash)
	if err != nil {
		event.Failed = true
		o.Audit.Observe(ctx, event)
		return errs.ErrInvalidCurrentPassword
	}
	hashed, err := crypto.Hash(in.NewPassword, crypto.Default)
	if err != nil {
		return err
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Actors.UpdatePasswordHash(ctx, actor.ID, hashed)
		if err != nil {
			return err
		}
		return o.Tokens.EndSessions(ctx, actor, "password_changed")
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, event)
	return nil
}

// PostChangeEmail initiates a dual-confirmation email change for the
// authenticated human actor (platform or project-scoped). Any previous
// incomplete email change request for the actor is replaced atomically, and
// two independent confirmation emails are queued — one to the current address
// and one to the requested new address.
//
// Whether newEmail already belongs to another account in scope is not
// checked here, so the response never reveals it; finalizeEmailChange
// enforces uniqueness when both sides have confirmed.
func (o *Operations) PostChangeEmail(ctx context.Context, in models.ChangeEmailInput) error {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return err
	}
	if actor.Email == nil {
		return errs.ErrHumanEmailRequired
	}

	oldEmail := strings.TrimSpace(strings.ToLower(*actor.Email))
	newEmail := strings.TrimSpace(strings.ToLower(in.NewEmail))
	if newEmail == oldEmail {
		return errs.ErrSameEmail
	}

	var project *models.Project
	if actor.ProjectID != nil {
		project, err = o.Projects.GetByID(ctx, *actor.ProjectID)
		if err != nil {
			return err
		}
	}

	oldRawToken, oldTokenHash, err := GenerateEmailChangeToken()
	if err != nil {
		return err
	}
	newRawToken, newTokenHash, err := GenerateEmailChangeToken()
	if err != nil {
		return err
	}
	expiresAt := o.now().Add(models.EmailChangeTTL)

	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.EmailChanges.DeleteActiveByActor(ctx, actor.ID)
		if err != nil {
			return err
		}
		_, err = o.EmailChanges.Create(ctx, models.EmailChangeRequest{
			ActorID:      actor.ID,
			OldEmail:     oldEmail,
			NewEmail:     newEmail,
			OldTokenHash: oldTokenHash,
			NewTokenHash: newTokenHash,
			ExpiresAt:    expiresAt,
		})
		return err
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserEmailChangeRequested, actor))

	return o.EmailSender.SendEmailChange(ctx, actor, project, newEmail, oldRawToken, newRawToken)
}

// PostConfirmEmailChange redeems one of the two confirmation tokens for a
// pending email change. Once both the old and new addresses have confirmed,
// the actor's email is updated atomically, marked verified, and all active
// sessions are revoked.
func (o *Operations) PostConfirmEmailChange(ctx context.Context, in models.ConfirmEmailChangeInput) (*models.ConfirmEmailChangeOutput, error) {
	tokenHash := HashEmailChangeToken(in.Token)
	var out models.ConfirmEmailChangeOutput
	var changed *models.Actor // set once both sides confirmed

	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		req, err := o.EmailChanges.GetByTokenHash(ctx, tokenHash)
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return errs.ErrInvalidEmailChangeToken
			}
			return err
		}
		if req.CompletedAt != nil {
			return errs.ErrEmailChangeAlreadyCompleted
		}
		now := o.now()
		if !req.ExpiresAt.After(now) {
			return errs.ErrEmailChangeExpired
		}

		// Each token is single-use: redeeming a side twice is refused.
		if req.OldTokenHash == tokenHash {
			if req.OldConfirmedAt != nil {
				return errs.ErrInvalidEmailChangeToken
			}
			req, err = o.EmailChanges.ConfirmOld(ctx, req.ID)
		} else {
			if req.NewConfirmedAt != nil {
				return errs.ErrInvalidEmailChangeToken
			}
			req, err = o.EmailChanges.ConfirmNew(ctx, req.ID)
		}
		if err != nil {
			return err
		}

		if req.OldConfirmedAt != nil && req.NewConfirmedAt != nil {
			req, changed, err = o.finalizeEmailChange(ctx, req, now)
			if err != nil {
				return err
			}
		}

		out = models.ConfirmEmailChangeOutput{
			Completed:    req.CompletedAt != nil,
			OldConfirmed: req.OldConfirmedAt != nil,
			NewConfirmed: req.NewConfirmedAt != nil,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if changed != nil {
		o.Audit.Observe(ctx, audit.ByUser(models.AuditUserEmailChanged, changed))
	}
	return &out, nil
}

// finalizeEmailChange moves the account to its new email. It returns the
// completed request and the account as it was before.
func (o *Operations) finalizeEmailChange(ctx context.Context, req *models.EmailChangeRequest, now time.Time) (*models.EmailChangeRequest, *models.Actor, error) {
	actor, err := o.Actors.GetByID(ctx, req.ActorID)
	if err != nil {
		return nil, nil, err
	}
	// A deactivated account, or one whose email moved on since the request
	// was made, cannot complete a stale change.
	if actor.DeactivatedAt != nil || actor.Email == nil || !strings.EqualFold(*actor.Email, req.OldEmail) {
		return nil, nil, errs.ErrInvalidEmailChangeToken
	}
	existing, err := o.Actors.GetByEmail(ctx, req.NewEmail, actor.ProjectID)
	if err == nil && existing.ID != actor.ID {
		return nil, nil, errs.ErrEmailTakenForScope
	}
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, nil, err
	}
	err = o.Gate.CheckEmail(ctx, actor.ProjectID, req.NewEmail)
	if err != nil {
		return nil, nil, err
	}
	err = o.Actors.UpdateEmail(ctx, actor.ID, req.NewEmail, now)
	if err != nil {
		return nil, nil, err
	}
	completed, err := o.EmailChanges.Complete(ctx, req.ID)
	if err != nil {
		return nil, nil, err
	}
	err = o.Tokens.EndSessions(ctx, actor, "email_changed")
	if err != nil {
		return nil, nil, err
	}
	return completed, actor, nil
}

// PostDeactivate schedules the authenticated human actor for LGPD deletion
// with a 30-day grace window. Platform actors that still own active
// organizations are refused; platform actors with active personal projects
// must confirm their exact names so those projects can be paused together with
// the account. All active sessions are revoked and the actor's profile cache
// is purged.
func (o *Operations) PostDeactivate(ctx context.Context, confirmProjectNames *[]string) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	if ident.Sub.Type != models.HumanActorType {
		return errs.ErrHumanOnly
	}

	actor, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return err
	}
	if actor.Type != models.HumanActorType {
		return errs.ErrHumanOnly
	}

	ownedProjects, err := o.checkDeactivationPreconditions(ctx, actor, confirmProjectNames)
	if err != nil {
		return err
	}

	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Actors.Deactivate(ctx, actor.ID)
		if err != nil {
			return err
		}
		if len(ownedProjects) > 0 {
			err = o.Projects.DeactivatePersonalByOwner(ctx, actor.ID)
			if err != nil {
				return err
			}
		}
		return o.Tokens.EndSessions(ctx, actor, "account_deactivated")
	})
	if err != nil {
		return err
	}

	httpcache.Purge(ctx, cachetags.Profile(actor.ID), cachetags.ProfilesByHandle, cachetags.Directory)
	event := audit.ByUser(models.AuditUserDeactivated, actor)
	event.After = audit.Fields{"paused_projects": len(ownedProjects)}
	o.Audit.Observe(ctx, event)
	return nil
}

func (o *Operations) checkDeactivationPreconditions(ctx context.Context, actor *models.Actor, confirmProjectNames *[]string) ([]models.Project, error) {
	if actor.ProjectID != nil {
		return nil, nil
	}
	ownsOrg, err := o.Orgs.OwnsActiveOrganization(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	if ownsOrg {
		return nil, errs.ErrActorOwnsActiveOrganizations
	}

	ownedProjects, err := o.Projects.ListOwned(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	if len(ownedProjects) == 0 {
		return nil, nil
	}
	var provided []string
	if confirmProjectNames != nil {
		provided = *confirmProjectNames
	}
	if !projectNamesMatch(ownedProjects, provided) {
		return nil, errs.ErrProjectNamesConfirmationMismatch
	}
	return ownedProjects, nil
}

// projectNamesMatch checks that provided contains the exact same multiset of
// trimmed project names as owned, independent of order.
func projectNamesMatch(owned []models.Project, provided []string) bool {
	if len(owned) != len(provided) {
		return false
	}
	counts := make(map[string]int, len(owned))
	for _, p := range owned {
		counts[strings.TrimSpace(p.Name)]++
	}
	for _, name := range provided {
		trimmed := strings.TrimSpace(name)
		counts[trimmed]--
		if counts[trimmed] < 0 {
			return false
		}
	}
	return true
}

// PostForgotPassword mints and dispatches a reset link for the actor's email.
// It always succeeds from the caller's perspective (anti-enumeration):
// unknown emails and passwordless (OAuth-only) accounts are silent no-ops.
func (o *Operations) PostForgotPassword(ctx context.Context, in models.ForgotPasswordInput) error {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	actor, err := o.Actors.GetByEmail(ctx, email, in.ProjectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil
		}
		return err
	}
	// An OAuth-only account has no password to reset; sending a link would
	// only let an attacker turn it into a password account.
	if actor.PasswordHash == nil {
		return nil
	}

	var project *models.Project
	if in.ProjectID != nil {
		project, err = o.Projects.GetByID(ctx, *in.ProjectID)
		if err != nil {
			return err
		}
	}
	err = o.EmailSender.SendReset(ctx, actor, project)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue password reset email",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
	return nil
}

// PostResetPassword redeems a single-use reset link through the token module:
// validates the HMAC JWT (signature, purpose, expiry), consumes the jti
// anti-replay record, replaces the actor's password hash, and ends every
// session the actor had, in one transaction: whoever held the old password
// may hold a session too. Unlike verification, reset is never idempotent —
// a consumed token is dead, and the user requests a new link if they need
// another reset.
func (o *Operations) PostResetPassword(ctx context.Context, in models.ResetPasswordInput) error {
	actorID, err := o.ActionTokens.Redeem(ctx, models.PasswordResetActionTokenPurpose, in.Token)
	if err != nil {
		return err
	}

	hashed, err := crypto.Hash(in.Password, crypto.Default)
	if err != nil {
		return err
	}
	var actor *models.Actor
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Actors.UpdatePasswordHash(ctx, actorID, hashed)
		if err != nil {
			return err
		}
		actor, err = o.Actors.GetByID(ctx, actorID)
		if err != nil {
			return err
		}
		return o.Tokens.EndSessions(ctx, actor, "password_reset")
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserPasswordReset, actor))
	return nil
}

// PostRefresh rotates the session: the tokens module verifies the old refresh
// token, blacklists it and the access token it anchors, and mints a fresh
// pair for the actor. Fail-closed — if the old pair cannot be revoked, no
// new pair is issued.
func (o *Operations) PostRefresh(ctx context.Context, refreshToken string) (*models.UserTokensOutput, error) {
	actor, tokens, err := o.Tokens.Rotate(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserTokenRefreshed, actor))
	return tokens, nil
}

// PostRegister registers a password account, with the ticks of the scope's
// legal documents.
func (o *Operations) PostRegister(ctx context.Context, in models.IDXRegisterInput) error {
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))

	hashedPassword, err := crypto.Hash(in.Password, crypto.Default)
	if err != nil {
		return err
	}

	var project *models.Project
	if in.ProjectID != nil {
		project, err = o.Projects.GetByID(ctx, *in.ProjectID)
		if err != nil {
			return err
		}
	}
	err = o.Gate.CheckSignUp(ctx, in.ProjectID)
	if err != nil {
		return err
	}

	docs, err := o.Legal.CheckTicks(ctx, in.ProjectID, nil, in.Documents)
	if err != nil {
		return err
	}

	// The account and its acceptances commit together, so neither exists
	// without the other.
	var actor *models.Actor
	var place sessiongate.Place
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		place, err = o.Gate.TakePlace(ctx, in.ProjectID)
		if err != nil {
			return err
		}
		// Here, and not before the ticks are checked, so that a banned email
		// answers what a taken one does and as late.
		err = o.Gate.CheckEmail(ctx, in.ProjectID, in.Email)
		if err != nil {
			return err
		}
		actor, err = o.Actors.Register(ctx, models.Actor{
			ProjectID:    in.ProjectID,
			AuthMethod:   models.PasswordAuthMethod,
			PasswordHash: &hashedPassword,
			Email:        &in.Email,
			Type:         models.HumanActorType,
		})
		if err != nil {
			return err
		}
		docs, err = o.Legal.RecordAcceptances(ctx, actor, docs, models.LegalAcceptedAtSignUp)
		return err
	})
	if err != nil {
		return err
	}

	o.Audit.Observe(ctx, signedUp(actor))
	o.Legal.ObserveAcceptances(ctx, actor, docs)
	place.Taken(ctx)

	// Always dispatch a verification email. A failure to enqueue is not
	// the user's fault (the account exists); log it and let the user
	// recover via resend-verification.
	err = o.EmailSender.SendVerify(ctx, actor, project)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue verification email",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}

	return nil
}

// signedUp is the sign-up of an account with a password.
func signedUp(actor *models.Actor) audit.Event {
	event := audit.ByUser(models.AuditUserSignedUp, actor)
	event.After = audit.Fields{"method": models.PasswordAuthMethod}
	return event
}

// GetSetup answers whether setup is still open: nil until it completes,
// then ErrSetupComplete.
func (o *Operations) GetSetup(ctx context.Context) error {
	done, err := o.SetupState.Check(ctx)
	if err != nil {
		return err
	}
	if done {
		return errs.ErrSetupComplete
	}
	return nil
}

// PostSetup creates the first platform admin, signs them in and closes
// setup.
func (o *Operations) PostSetup(ctx context.Context, email, password string) (*models.UserTokensOutput, error) {
	err := o.GetSetup(ctx)
	if err != nil {
		return nil, err
	}
	err = o.Setup(ctx, models.SetupInput{Email: email, Password: password})
	if err != nil {
		return nil, err
	}
	tokens, err := o.login(ctx, models.IDXLoginInput{Email: strings.TrimSpace(strings.ToLower(email)), Password: password})
	if err != nil {
		return nil, err
	}
	o.SetupState.MarkComplete()
	return tokens, nil
}

func (o *Operations) Setup(ctx context.Context, in models.SetupInput) error {
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))

	hashedPassword, err := crypto.Hash(in.Password, crypto.Default)
	if err != nil {
		return err
	}

	var actor *models.Actor
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		// PostSetup checked setup already, but two first setups can both
		// pass that check. Under the lock only the first one finds the
		// database empty.
		err := o.Actors.LockSetup(ctx)
		if err != nil {
			return err
		}
		done, err := o.Actors.HasAny(ctx)
		if err != nil {
			return err
		}
		if done {
			return errs.ErrSetupComplete
		}
		actor, err = o.Actors.Register(ctx, models.Actor{
			AuthMethod:   models.PasswordAuthMethod,
			PasswordHash: &hashedPassword,
			Email:        &in.Email,
			Type:         models.HumanActorType,
		})
		if err != nil {
			return err
		}

		_, err = o.PlatformRoles.Give(ctx, actor.ID, models.PlatformRoleSuperAdmin, nil)
		if err != nil {
			return err
		}
		event := audit.ByUser(models.AuditPlatformRoleGranted, actor)
		event.After = audit.Fields{"role": models.PlatformRoleSuperAdmin}
		return o.Audit.Record(ctx, event)
	})
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, signedUp(actor))
	return nil
}

// PostVerifyEmail redeems a single-use verify link through the token module:
// validates the HMAC JWT (signature, purpose, expiry), consumes the jti
// anti-replay record, and stamps the actor verified. A consumed link on an
// already-verified account succeeds (idempotent) — that fall-through is
// actor-state policy, so it lives here: the anti-replay table still blocks
// replaying a token against an unverified account.
func (o *Operations) PostVerifyEmail(ctx context.Context, in models.VerifyEmailInput) error {
	actorID, err := o.ActionTokens.Redeem(ctx, models.EmailVerifyActionTokenPurpose, in.Token)
	if err != nil {
		if !errors.Is(err, errs.ErrActionTokenUsed) {
			return err
		}
		actor, aerr := o.Actors.GetByID(ctx, actorID)
		if aerr != nil {
			return aerr
		}
		if actor.VerifiedAt != nil {
			return nil
		}
		return err
	}

	err = o.Actors.SetVerifiedAt(ctx, actorID, time.Now())
	if err != nil {
		return err
	}

	if o.Invitations != nil || o.Audit != nil {
		o.afterVerified(ctx, actorID)
	}
	return nil
}

// afterVerified records the verification and delivers the invitations that
// were waiting for it. The email is verified either way, so a failure is
// only logged.
func (o *Operations) afterVerified(ctx context.Context, actorID uuid.UUID) {
	actor, err := o.Actors.GetByID(ctx, actorID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to load actor after verifying its email",
			slog.String("actor_id", actorID.String()),
			telemetry.Err(err),
		)
		o.Audit.Observe(ctx, audit.Event{Action: models.AuditUserEmailVerified, Target: &actorID, Actor: &actorID})
		return
	}
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserEmailVerified, actor))
	if o.Invitations == nil || actor.ProjectID != nil || actor.Email == nil {
		return
	}
	err = o.Invitations.BackfillNotificationsForActor(ctx, actor.ID, *actor.Email)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to backfill invitation notifications",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
}

// PostResendVerification mints and dispatches a fresh verify link. It always
// succeeds from the caller's perspective (anti-enumeration): unknown
// emails and already-verified accounts are silent no-ops.
func (o *Operations) PostResendVerification(ctx context.Context, in models.ResendVerificationInput) error {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	actor, err := o.Actors.GetByEmail(ctx, email, in.ProjectID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil
		}
		return err
	}
	if actor.VerifiedAt != nil || actor.Email == nil {
		return nil
	}

	var project *models.Project
	if in.ProjectID != nil {
		project, err = o.Projects.GetByID(ctx, *in.ProjectID)
		if err != nil {
			return err
		}
	}
	err = o.EmailSender.SendVerify(ctx, actor, project)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue verification email",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
	return nil
}
