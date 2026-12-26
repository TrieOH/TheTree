package authn

import (
	"IdentityX/errs"
	"IdentityX/internal/accounts"
	"IdentityX/internal/audit"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/members"
	"IdentityX/internal/sessiongate"
	"IdentityX/internal/setup"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"IdentityX/models"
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

	"github.com/TrieOH/ts/kit/values"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"
)

// EmailSender dispatches auth emails for an actor: verify, reset, and
// dual-confirmation email change. project is nil for platform-level actors.
type EmailSender interface {
	SendVerify(ctx context.Context, actor *models.Actor, project *models.Project) error
	SendReset(ctx context.Context, actor *models.Actor, project *models.Project) error
	SendEmailChange(ctx context.Context, actor *models.Actor, project *models.Project, newEmail, oldRawToken, newRawToken string) error
}

type Deps struct {
	DB           *sqlc.DB
	Tokens       *tokens.Manager
	ActionTokens *tokens.ActionTokenManager
	EmailSender  EmailSender
	Legal        *legal_documents.Operations
	// Gate refuses sign-ins and sign-ups to the banned, and to a closed
	// project. Nil lets everybody through.
	Gate        *sessiongate.Gate
	Invitations accounts.InvitationBackfiller
	SetupState  *setup.State
	Audit       *audit.Log
	// APIKeys forgets the keys that a new password or a closed account stops.
	APIKeys           *api_keys.Operations
	Now               func() time.Time
	DisableLoginLimit bool
}

// Operations owns the session and account lifecycle (login, registration,
// refresh, logout, setup, JWKS, password/email management, and deactivation).
type Operations struct {
	Deps

	logins    *loginLimit
	passwords *passwordQueue
}

func New(d Deps) *Operations {
	return &Operations{Deps: d, logins: newLoginLimit(), passwords: newPasswordQueue()}
}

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

func HashEmailChangeToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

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
func (o *Operations) GetIntrospect(ctx context.Context, caller *models.Identity) (*models.Identity, error) {
	out := *caller
	if out.NeedsPasswordSetup() {
		actor, err := o.DB.GetActorByID(ctx, out.Sub.ID)
		if err != nil {
			return nil, err
		}
		out.HasPassword = actor.PasswordHash != nil
		out.PasswordSetupRequired = !out.HasPassword
	}
	if out.LegalAcceptanceOverdue(o.now()) {
		err := o.Legal.CheckAccess(ctx, out.Sub.ID)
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
func (o *Operations) PostSetPassword(ctx context.Context, caller *models.Identity, in models.SetPasswordInput) (*models.UserTokensOutput, error) {
	actor, err := accounts.Human(ctx, o.DB, caller)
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
	hashed, err := o.passwords.hash(ctx, string(in.Password))
	if err != nil {
		return nil, err
	}
	accessToken, _ := models.RequireAccessToken(ctx)
	out, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.UserTokensOutput, error) {
		set, err := o.DB.SetActorPasswordHashIfUnset(ctx, sqlc.SetActorPasswordHashIfUnsetParams{ActorID: actor.ID, PasswordHash: &hashed})
		if err != nil {
			return nil, err
		}
		if set == 0 {
			return nil, errs.ErrPasswordAlreadySet
		}
		docs, err = o.Legal.RecordAcceptances(ctx, actor, docs, models.LegalAcceptedAtSetPassword)
		if err != nil {
			return nil, err
		}
		if accessToken != "" {
			err = o.Tokens.Revoke(ctx, accessToken)
			if err != nil {
				return nil, err
			}
		}
		actor.PasswordHash = &hashed
		return o.Tokens.Mint(ctx, actor)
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

	if in.ProjectID != nil {
		_, err := o.DB.GetProjectByID(ctx, *in.ProjectID)
		if err != nil {
			return nil, err
		}
	}
	if o.DisableLoginLimit {
		return o.login(ctx, in)
	}

	acc, client := account{email: string(in.Email)}, clientinfo.LimitKey(ctx, in.ProjectID)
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
	actor, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: string(in.Email), ProjectID: in.ProjectID})
	if errors.Is(err, database.ErrNotFound) {
		o.Audit.FailedIf(ctx, err, failedLogin(nil, in.ProjectID))
		return nil, errs.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	tokens, err := o.passwordLogin(ctx, actor, in)
	if errors.Is(err, errs.ErrInvalidCredentials) {
		o.Audit.FailedIf(ctx, err, failedLogin(&actor.ID, in.ProjectID))
	}
	if _, banned := errors.AsType[*errs.AccountBannedError](err); banned {
		event := failedLogin(&actor.ID, in.ProjectID)
		event.After["reason"] = "banned"
		o.Audit.FailedIf(ctx, err, event)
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
		After:     audit.Fields{"method": models.PasswordAuthMethod},
	}
}

// recordRefusedLogin records a login the limit refused, as a failed login of
// the account it named, if there is one.
func (o *Operations) recordRefusedLogin(ctx context.Context, in models.IDXLoginInput) {
	lookup, cancel := context.WithTimeout(ctx, refusedLookupTimeout)
	defer cancel()
	var accountID *uuid.UUID
	actor, err := o.DB.GetActorByEmail(lookup, sqlc.GetActorByEmailParams{Email: string(in.Email), ProjectID: in.ProjectID})
	if err == nil {
		accountID = &actor.ID
	} else if !errors.Is(err, database.ErrNotFound) {
		telemetry.Log().WarnContext(ctx, "refused login recorded without its account", telemetry.Err(err))
	}
	event := failedLogin(accountID, in.ProjectID)
	event.After["reason"] = "rate_limited"
	o.Audit.FailedIf(ctx, httpserver.ErrRateLimited, event)
}

func (o *Operations) passwordLogin(ctx context.Context, actor *models.Actor, in models.IDXLoginInput) (*models.UserTokensOutput, error) {
	var err error
	if actor.PasswordHash == nil {
		return nil, errs.ErrInvalidCredentials
	}
	right, err := o.passwords.verify(ctx, string(in.Password), *actor.PasswordHash)
	if err != nil {
		return nil, err
	}
	if !right {
		return nil, errs.ErrInvalidCredentials
	}
	// Before the login brings a deactivated account back.
	err = o.Gate.CheckSignIn(ctx, actor)
	if err != nil {
		return nil, err
	}
	if actor.DeactivatedAt != nil {
		err = o.DB.WithTx(ctx, func(ctx context.Context) error {
			return accounts.Reactivate(ctx, o.DB, actor)
		})
		if err != nil {
			return nil, err
		}
		accounts.Reactivated(ctx, actor)
		o.Audit.Observe(ctx, audit.ByUser(models.AuditUserReactivated, actor))
	}
	o.rehash(ctx, actor, string(in.Password))
	err = o.DB.UpdateActorLastLoginAt(ctx, actor.ID)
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
	hashed, err := o.passwords.hash(ctx, password)
	if err == nil {
		err = o.DB.UpdateActorPasswordHash(ctx, sqlc.UpdateActorPasswordHashParams{ActorID: actor.ID, PasswordHash: &hashed})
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
func (o *Operations) PostLogout(ctx context.Context, caller *models.Identity) error {
	accessToken, err := models.RequireAccessToken(ctx)
	if err != nil {
		return err
	}
	err = o.Tokens.Revoke(ctx, accessToken)
	if err != nil {
		return err
	}
	o.Audit.Observe(ctx, audit.Event{Action: models.AuditUserLogout, Target: &caller.Sub.ID, ProjectID: caller.Sub.ProjectID})
	return nil
}

// PostLogoutAll revokes every active session (access and refresh tokens)
// belonging to the authenticated human actor across all devices. Works for
// both platform and project-scoped actors; service/machine actors are refused.
func (o *Operations) PostLogoutAll(ctx context.Context, caller *models.Identity) error {
	actor, err := accounts.Human(ctx, o.DB, caller)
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

// PostChangePassword verifies the authenticated human actor's current
// password, replaces it with the new password, and revokes all active
// sessions in one transaction. Accounts without a password set (OAuth-only)
// are refused with ErrNoPasswordSet.
func (o *Operations) PostChangePassword(ctx context.Context, caller *models.Identity, in models.ChangePasswordInput) error {
	actor, err := accounts.Human(ctx, o.DB, caller)
	if err != nil {
		return err
	}
	if actor.PasswordHash == nil {
		return errs.ErrNoPasswordSet
	}
	event := audit.ByUser(models.AuditUserPasswordChanged, actor)
	right, err := o.passwords.verify(ctx, in.CurrentPassword, *actor.PasswordHash)
	if err != nil {
		return err
	}
	if !right {
		o.Audit.FailedIf(ctx, errs.ErrInvalidCurrentPassword, event)
		return errs.ErrInvalidCurrentPassword
	}
	hashed, err := o.passwords.hash(ctx, string(in.NewPassword))
	if err != nil {
		return err
	}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.UpdateActorPasswordHash(ctx, sqlc.UpdateActorPasswordHashParams{ActorID: actor.ID, PasswordHash: &hashed})
		if err != nil {
			return err
		}
		err = o.revokeKeys(ctx, actor, in.RevokeAPIKeys, &event)
		if err != nil {
			return err
		}
		return o.Tokens.EndSessions(ctx, actor, "password_changed")
	})
	if err != nil {
		return err
	}
	o.forgetKeys(in.RevokeAPIKeys)
	o.Audit.Observe(ctx, event)
	return nil
}

// revokeKeys ends the account's API keys when whoever sets a new password asks
// for it, in the caller's transaction. forgetKeys comes after it.
func (o *Operations) revokeKeys(ctx context.Context, actor *models.Actor, asked *bool, event *audit.Event) error {
	if asked == nil || !*asked {
		return nil
	}
	n, err := o.DB.RevokeApiKeysOf(ctx, actor.ID)
	event.After = audit.Fields{"revoked_api_keys": n}
	return err
}

func (o *Operations) forgetKeys(asked *bool) {
	if asked != nil && *asked {
		o.APIKeys.Forget()
	}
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
func (o *Operations) PostChangeEmail(ctx context.Context, caller *models.Identity, in models.ChangeEmailInput) error {
	actor, err := accounts.Human(ctx, o.DB, caller)
	if err != nil {
		return err
	}
	if actor.Email == nil {
		return errs.ErrHumanEmailRequired
	}

	oldEmail := strings.TrimSpace(strings.ToLower(*actor.Email))
	newEmail := string(in.NewEmail)
	if newEmail == oldEmail {
		return errs.ErrSameEmail
	}

	var project *models.Project
	if actor.ProjectID != nil {
		project, err = o.DB.GetProjectByID(ctx, *actor.ProjectID)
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

	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.DeleteActiveEmailChangeRequestByActor(ctx, actor.ID)
		if err != nil {
			return err
		}
		_, err = o.DB.CreateEmailChangeRequest(ctx, sqlc.CreateEmailChangeRequestParams{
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

	err := o.DB.WithTx(ctx, func(ctx context.Context) error {
		req, err := o.DB.GetEmailChangeRequestByTokenHash(ctx, tokenHash)
		if err != nil {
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
			req, err = o.DB.ConfirmEmailChangeOld(ctx, req.ID)
		} else {
			if req.NewConfirmedAt != nil {
				return errs.ErrInvalidEmailChangeToken
			}
			req, err = o.DB.ConfirmEmailChangeNew(ctx, req.ID)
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
	actor, err := o.DB.GetActorByID(ctx, req.ActorID)
	if err != nil {
		return nil, nil, err
	}
	// A deactivated account, or one whose email moved on since the request
	// was made, cannot complete a stale change.
	if actor.DeactivatedAt != nil || actor.Email == nil || !strings.EqualFold(*actor.Email, req.OldEmail) {
		return nil, nil, errs.ErrInvalidEmailChangeToken
	}
	existing, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: req.NewEmail, ProjectID: actor.ProjectID})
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
	err = o.DB.UpdateActorEmail(ctx, sqlc.UpdateActorEmailParams{ActorID: actor.ID, Email: &req.NewEmail, VerifiedAt: &now})
	if err != nil {
		return nil, nil, err
	}
	// The links that went to the old address.
	err = o.DB.DeleteEmailedLinksOf(ctx, actor.ID)
	if err != nil {
		return nil, nil, err
	}
	completed, err := o.DB.CompleteEmailChangeRequest(ctx, req.ID)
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
func (o *Operations) PostDeactivate(ctx context.Context, caller *models.Identity, confirmProjectNames *[]string) error {
	actor, err := accounts.Human(ctx, o.DB, caller)
	if err != nil {
		return err
	}

	ownedProjects, err := o.checkDeactivationPreconditions(ctx, actor, confirmProjectNames)
	if err != nil {
		return err
	}

	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		err := o.DB.DeactivateActor(ctx, actor.ID)
		if err != nil {
			return err
		}
		if len(ownedProjects) > 0 {
			err = o.DB.DeactivatePersonalProjectsByOwner(ctx, &actor.ID)
			if err != nil {
				return err
			}
		}
		err = members.TellOfKeysLeft(ctx, o.DB, actor.ID, nil, nil)
		if err != nil {
			return err
		}
		return o.Tokens.EndSessions(ctx, actor, "account_deactivated")
	})
	if err != nil {
		return err
	}

	o.APIKeys.Forget()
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
	ownsOrg, err := o.DB.ActorOwnsActiveOrganization(ctx, &actor.ID)
	if err != nil {
		return nil, err
	}
	if ownsOrg {
		return nil, errs.ErrActorOwnsActiveOrganizations
	}

	ownedProjects, err := o.DB.ListOwnedProjects(ctx, &actor.ID)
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

// emailScope is the project whose links an email carries, nil for IdentityX's
// own.
func (o *Operations) emailScope(ctx context.Context, projectID *uuid.UUID) (*models.Project, error) {
	if projectID == nil {
		//nolint:nilnil // IdentityX itself has no project: a normal state
		return nil, nil
	}
	return o.DB.GetProjectByID(ctx, *projectID)
}

// PostForgotPassword mints and dispatches a reset link for the actor's email.
// It always succeeds from the caller's perspective (anti-enumeration):
// unknown emails and passwordless (OAuth-only) accounts are silent no-ops.
func (o *Operations) PostForgotPassword(ctx context.Context, in models.ForgotPasswordInput) error {
	// Before the account, so that a project that isn't there answers the same
	// whether or not the email has one.
	project, err := o.emailScope(ctx, in.ProjectID)
	if err != nil {
		return err
	}
	email := string(in.Email)
	actor, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: email, ProjectID: in.ProjectID})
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

	err = o.EmailSender.SendReset(ctx, actor, project)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to enqueue password reset email",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
	return nil
}

// PostResetPassword consumes the single-use reset link and hashes the new
// password, then updates the password hash and revokes all active sessions in
// one transaction. Unlike verification, reset is never idempotent.
func (o *Operations) PostResetPassword(ctx context.Context, in models.ResetPasswordInput) error {
	hashed, actorID, err := o.redeemReset(ctx, in)
	if err != nil {
		return err
	}
	var proves bool
	var event audit.Event
	actor, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Actor, error) {
		actor, err := o.DB.GetActorByIDForUpdate(ctx, actorID)
		if err != nil {
			return nil, err
		}
		proves = actor.VerifiedAt == nil
		if proves {
			// The link went to the email, so opening it proves it.
			err = accounts.TakeOver(ctx, o.DB, actor)
			if err != nil {
				return nil, err
			}
		}
		err = o.DB.UpdateActorPasswordHash(ctx, sqlc.UpdateActorPasswordHashParams{ActorID: actorID, PasswordHash: &hashed})
		if err != nil {
			return nil, err
		}
		event = audit.ByUser(models.AuditUserPasswordReset, actor)
		err = o.revokeKeys(ctx, actor, in.RevokeAPIKeys, &event)
		if err != nil {
			return nil, err
		}
		return actor, o.Tokens.EndSessions(ctx, actor, "password_reset")
	})
	if err != nil {
		return err
	}
	o.forgetKeys(in.RevokeAPIKeys)
	o.Audit.Observe(ctx, event)
	if proves {
		o.Audit.Observe(ctx, audit.ByUser(models.AuditUserEmailVerified, actor))
		accounts.Verified(ctx, o.Invitations, actor)
	}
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

// redeemReset spends the reset link and hashes the new password. It waits for
// its turn first: a link spent by a request that is then told to retry would
// be lost.
func (o *Operations) redeemReset(ctx context.Context, in models.ResetPasswordInput) (hashed string, actorID uuid.UUID, err error) {
	leave, err := o.passwords.enter(ctx)
	if err != nil {
		return "", uuid.Nil(), err
	}
	defer leave()
	actorID, err = o.ActionTokens.Redeem(ctx, models.PasswordResetActionTokenPurpose, in.Token)
	if err != nil {
		return "", uuid.Nil(), err
	}
	hashed, err = crypto.Hash(string(in.Password), crypto.Default)
	return hashed, actorID, err
}

// PostRegister registers a password account, with the ticks of the scope's
// legal documents.
func (o *Operations) PostRegister(ctx context.Context, in models.IDXRegisterInput) error {

	hashedPassword, err := o.passwords.hash(ctx, string(in.Password))
	if err != nil {
		return err
	}

	var project *models.Project
	if in.ProjectID != nil {
		project, err = o.DB.GetProjectByID(ctx, *in.ProjectID)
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
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		var err error
		place, err = o.Gate.TakePlace(ctx, in.ProjectID)
		if err != nil {
			return err
		}
		// Here, and not before the ticks are checked, so that a banned email
		// answers what a taken one does and as late.
		err = o.Gate.CheckEmail(ctx, in.ProjectID, string(in.Email))
		if err != nil {
			return err
		}
		actor, err = o.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
			ProjectID:    in.ProjectID,
			AuthMethod:   models.PasswordAuthMethod,
			PasswordHash: &hashedPassword,
			Email:        (*string)(&in.Email),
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

func (o *Operations) PostSetup(ctx context.Context, email values.Email, password values.Password) (*models.UserTokensOutput, error) {
	err := o.GetSetup(ctx)
	if err != nil {
		return nil, err
	}
	err = o.createSuperAdmin(ctx, string(email), string(password))
	if err != nil {
		return nil, err
	}
	tokens, err := o.login(ctx, models.IDXLoginInput{Email: email, Password: password})
	if err != nil {
		return nil, err
	}
	o.SetupState.MarkComplete()
	return tokens, nil
}

// createSuperAdmin makes the platform's first actor. email is already
// normalized.
func (o *Operations) createSuperAdmin(ctx context.Context, email, password string) error {
	hashedPassword, err := o.passwords.hash(ctx, password)
	if err != nil {
		return err
	}

	var actor *models.Actor
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		// PostSetup checked setup already, but two first setups can both
		// pass that check. Under the lock only the first one finds the
		// database empty.
		err := o.DB.LockSetup(ctx)
		if err != nil {
			return err
		}
		done, err := o.DB.HasAnyActor(ctx)
		if err != nil {
			return err
		}
		if done {
			return errs.ErrSetupComplete
		}
		actor, err = o.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
			AuthMethod:   models.PasswordAuthMethod,
			PasswordHash: &hashedPassword,
			Email:        &email,
			Type:         models.HumanActorType,
		})
		if err != nil {
			return err
		}
		_, err = o.DB.GivePlatformRole(ctx, sqlc.GivePlatformRoleParams{ActorID: actor.ID, Role: models.PlatformRoleSuperAdmin})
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
		actor, aerr := o.DB.GetActorByID(ctx, actorID)
		if aerr != nil {
			return aerr
		}
		if actor.VerifiedAt != nil {
			return nil
		}
		return err
	}

	err = o.DB.UpdateActorVerifiedAt(ctx, sqlc.UpdateActorVerifiedAtParams{ActorID: actorID, VerifiedAt: new(time.Now())})
	if err != nil {
		return err
	}

	actor, err := o.DB.GetActorByID(ctx, actorID)
	if err != nil {
		// The email is verified either way.
		telemetry.Log().ErrorContext(ctx, "failed to load actor after verifying its email",
			slog.String("actor_id", actorID.String()),
			telemetry.Err(err),
		)
		o.Audit.Observe(ctx, audit.Event{Action: models.AuditUserEmailVerified, Target: &actorID, Actor: &actorID})
		return nil
	}
	o.Audit.Observe(ctx, audit.ByUser(models.AuditUserEmailVerified, actor))
	accounts.Verified(ctx, o.Invitations, actor)
	return nil
}

// PostResendVerification mints and dispatches a fresh verify link. It always
// succeeds from the caller's perspective (anti-enumeration): unknown
// emails and already-verified accounts are silent no-ops.
func (o *Operations) PostResendVerification(ctx context.Context, in models.ResendVerificationInput) error {
	// Before the account, so that a project that isn't there answers the same
	// whether or not the email has one.
	project, err := o.emailScope(ctx, in.ProjectID)
	if err != nil {
		return err
	}
	email := string(in.Email)
	actor, err := o.DB.GetActorByEmail(ctx, sqlc.GetActorByEmailParams{Email: email, ProjectID: in.ProjectID})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil
		}
		return err
	}
	if actor.VerifiedAt != nil || actor.Email == nil {
		return nil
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
