// Package authn is the authn feature: its repo, handlers and operations.
// Build wires it.
package authn

import (
	"IdentityX/errs"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/tos"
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
	// Tos owns the terms documents and the consent ledger; registration
	// gates on it and pins the acceptance row through it.
	Tos *tos.Operations
	// Invitations backfills pending invitation notifications when a platform
	// actor verifies their email. Optional (nil-safe in unit tests).
	Invitations ports.InvitationBackfiller
	// SetupState says whether setup has completed; the setup routes read
	// it and PostSetup closes it.
	SetupState *setup.State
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
// authenticated as, and whether it has a password. has_password comes from
// the credential for free; only a token minted while the account had no
// password re-reads the actor, so one set since (on another device) shows.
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
	return &out, nil
}

// PostSetPassword sets the first password of the authenticated human's
// account when it has none (OAuth-only), which lifts the password-setup
// gate. The request's own session ends and a fresh pair, minted without the
// password_setup_required claim, replaces it; other sessions keep working
// (the gate re-reads the actor for a flagged token) and lose the claim on
// their next refresh. An account with a password is refused: that is
// change-password's job, which proves the current one.
func (o *Operations) PostSetPassword(ctx context.Context, in models.SetPasswordInput) (*models.UserTokensOutput, error) {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return nil, err
	}
	if actor.PasswordHash != nil {
		return nil, errs.ErrPasswordAlreadySet
	}
	hashed, err := o.passwords.hash(ctx, in.Password)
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
	return out, nil
}

// PostLogin checks a password and opens a session. Failed logins are held
// back per address and per account (loginLimit).
func (o *Operations) PostLogin(ctx context.Context, in models.IDXLoginInput) (tokens *models.UserTokensOutput, err error) {
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))

	if in.ProjectID != nil {
		_, err = o.Projects.GetByID(ctx, *in.ProjectID)
		if err != nil {
			return nil, err
		}
	}
	if o.DisableLoginLimit {
		return o.login(ctx, in)
	}

	// A project's server names its users' IPs with the project's key. The
	// platform has no keys: logins to IdentityX itself count by the caller's
	// address, which for our own website is the user's (the API Worker's
	// Website entrypoint).
	acc, project := account{email: in.Email}, ""
	if in.ProjectID != nil {
		acc.project, project = *in.ProjectID, in.ProjectID.String()
	}
	done, err := o.logins.admit(ctx, httpserver.ClientFrom(ctx).Key(project), acc)
	if err != nil {
		return nil, err
	}
	tokens, err = o.login(ctx, in)
	done(err)
	return tokens, err
}

// login is PostLogin without the limit. in.Email is already normalized.
func (o *Operations) login(ctx context.Context, in models.IDXLoginInput) (*models.UserTokensOutput, error) {
	actor, err := o.Actors.GetByEmail(ctx, in.Email, in.ProjectID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if actor.PasswordHash == nil {
		return nil, errs.ErrInvalidCredentials
	}
	right, err := o.passwords.verify(ctx, in.Password, *actor.PasswordHash)
	if err != nil {
		return nil, err
	}
	if !right {
		return nil, errs.ErrInvalidCredentials
	}
	if actor.DeactivatedAt != nil {
		if time.Since(*actor.DeactivatedAt) >= models.AccountDeactivationGraceWindow {
			return nil, errs.ErrInvalidCredentials
		}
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
		httpcache.Purge(ctx, cachetags.Profile(actor.ID), cachetags.ProfilesByHandle)
	}
	o.rehash(ctx, actor, in.Password)
	err = o.Actors.UpdateLastLoginAt(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	o.stampUse(ctx, actor)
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
		err = o.Actors.UpdatePasswordHash(ctx, actor.ID, hashed)
	}
	if err != nil {
		telemetry.Log().WarnContext(ctx, "failed to rehash a password with the current parameters",
			slog.String("actor_id", actor.ID.String()),
			telemetry.Err(err),
		)
	}
}

// stampUse records the continued-use consent stamp: after a version's
// effective date, the first login or refresh records the ledger row (no-op
// before the date or when already accepted). A stamp failure must not block
// the login or refresh — the use happened either way; log it and move on.
func (o *Operations) stampUse(ctx context.Context, actor *models.Actor) {
	if actor.ProjectID == nil {
		return
	}
	err := o.Tos.StampUse(ctx, actor.ID, *actor.ProjectID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to stamp tos continued-use acceptance",
			slog.String("actor_id", actor.ID.String()),
			slog.String("project_id", actor.ProjectID.String()),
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
	return o.Tokens.Revoke(ctx, accessToken)
}

// PostLogoutAll revokes every active session (access and refresh tokens)
// belonging to the authenticated human actor across all devices. Works for
// both platform and project-scoped actors; service/machine actors are refused.
func (o *Operations) PostLogoutAll(ctx context.Context) error {
	actor, err := o.requireHumanCaller(ctx)
	if err != nil {
		return err
	}
	return o.Tokens.EndSessions(ctx, actor, "logout_all")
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
	right, err := o.passwords.verify(ctx, in.CurrentPassword, *actor.PasswordHash)
	if err != nil {
		return err
	}
	if !right {
		return errs.ErrInvalidCurrentPassword
	}
	hashed, err := o.passwords.hash(ctx, in.NewPassword)
	if err != nil {
		return err
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Actors.UpdatePasswordHash(ctx, actor.ID, hashed)
		if err != nil {
			return err
		}
		return o.Tokens.EndSessions(ctx, actor, "password_changed")
	})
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

	return o.EmailSender.SendEmailChange(ctx, actor, project, newEmail, oldRawToken, newRawToken)
}

// PostConfirmEmailChange redeems one of the two confirmation tokens for a
// pending email change. Once both the old and new addresses have confirmed,
// the actor's email is updated atomically, marked verified, and all active
// sessions are revoked.
func (o *Operations) PostConfirmEmailChange(ctx context.Context, in models.ConfirmEmailChangeInput) (*models.ConfirmEmailChangeOutput, error) {
	tokenHash := HashEmailChangeToken(in.Token)
	var out models.ConfirmEmailChangeOutput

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
			req, err = o.finalizeEmailChange(ctx, req, now)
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
	return &out, nil
}

func (o *Operations) finalizeEmailChange(ctx context.Context, req *models.EmailChangeRequest, now time.Time) (*models.EmailChangeRequest, error) {
	actor, err := o.Actors.GetByID(ctx, req.ActorID)
	if err != nil {
		return nil, err
	}
	// A deactivated account, or one whose email moved on since the request
	// was made, cannot complete a stale change.
	if actor.DeactivatedAt != nil || actor.Email == nil || !strings.EqualFold(*actor.Email, req.OldEmail) {
		return nil, errs.ErrInvalidEmailChangeToken
	}
	existing, err := o.Actors.GetByEmail(ctx, req.NewEmail, actor.ProjectID)
	if err == nil && existing.ID != actor.ID {
		return nil, errs.ErrEmailTakenForScope
	}
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	err = o.Actors.UpdateEmail(ctx, actor.ID, req.NewEmail, now)
	if err != nil {
		return nil, err
	}
	completed, err := o.EmailChanges.Complete(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	err = o.Tokens.EndSessions(ctx, actor, "email_changed")
	if err != nil {
		return nil, err
	}
	return completed, nil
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

	httpcache.Purge(ctx, cachetags.Profile(actor.ID), cachetags.ProfilesByHandle)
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
	hashed, actorID, err := o.redeemReset(ctx, in)
	if err != nil {
		return err
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Actors.UpdatePasswordHash(ctx, actorID, hashed)
		if err != nil {
			return err
		}
		actor, err := o.Actors.GetByID(ctx, actorID)
		if err != nil {
			return err
		}
		return o.Tokens.EndSessions(ctx, actor, "password_reset")
	})
}

// PostRefresh rotates the session: the tokens module verifies the old refresh
// token, blacklists it and the access token it anchors, and mints a fresh
// pair for the actor. Fail-closed — if the old pair cannot be revoked, no
// new pair is issued. A refresh is continued use too, so it stamps the
// consent ledger like a login does: a user kept signed in across a new
// version's effective date still gets their row for it.
func (o *Operations) PostRefresh(ctx context.Context, refreshToken string) (*models.UserTokensOutput, error) {
	actor, tokens, err := o.Tokens.Rotate(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	o.stampUse(ctx, actor)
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
	hashed, err = crypto.Hash(in.Password, crypto.Default)
	return hashed, actorID, err
}

// PostRegister registers a password account. A missing acceptedTos is no
// consent.
func (o *Operations) PostRegister(ctx context.Context, email, password string, acceptedTos *bool, projectID *uuid.UUID) error {
	return o.Register(ctx, models.IDXRegisterInput{
		Email:       email,
		Password:    password,
		ProjectID:   projectID,
		AcceptedTos: acceptedTos != nil && *acceptedTos,
	})
}

func (o *Operations) Register(ctx context.Context, in models.IDXRegisterInput) error {
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))

	hashedPassword, err := o.passwords.hash(ctx, in.Password)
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

	// Consent gate: a project with terms only accepts registrations that
	// explicitly agreed to them. Projects without terms (v0) skip the
	// gate entirely — there is nothing to agree to.
	var currentTos *models.TermsOfService
	if in.ProjectID != nil {
		var hasTos bool
		currentTos, hasTos, err = o.Tos.CurrentTos(ctx, *in.ProjectID)
		if err != nil {
			return err
		}
		if hasTos && !in.AcceptedTos {
			return errs.ErrTermsNotAccepted
		}
	}

	// The account and its consent row commit together: a compliance
	// artifact must never exist without the ledger entry that proves it.
	// A failure here rolls back the actor and the registration 500s —
	// the user retries, nothing half-created.
	var actor *models.Actor
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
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
		if currentTos != nil {
			return o.Tos.BindRegistration(ctx, actor.ID, *in.ProjectID, currentTos)
		}
		return nil
	})
	if err != nil {
		return err
	}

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

	hashedPassword, err := o.passwords.hash(ctx, in.Password)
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
		return nil
	})
	if err != nil {
		return err
	}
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

	if o.Invitations != nil {
		actor, aerr := o.Actors.GetByID(ctx, actorID)
		if aerr != nil {
			telemetry.Log().ErrorContext(ctx, "failed to load actor for invitation backfill",
				slog.String("actor_id", actorID.String()),
				telemetry.Err(aerr),
			)
		} else if actor.ProjectID == nil && actor.Email != nil {
			berr := o.Invitations.BackfillNotificationsForActor(ctx, actor.ID, *actor.Email)
			if berr != nil {
				telemetry.Log().ErrorContext(ctx, "failed to backfill invitation notifications",
					slog.String("actor_id", actor.ID.String()),
					telemetry.Err(berr),
				)
			}
		}
	}
	return nil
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
