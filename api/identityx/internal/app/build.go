package app

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"IdentityX/internal/authz"
	"IdentityX/internal/config"
	"IdentityX/internal/domains"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/action_tokens"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/blacklist"
	"IdentityX/internal/features/crypto_keys"
	"IdentityX/internal/features/email_templates"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/oauth_providers"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/platform_roles"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/tos"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keys"
	"IdentityX/internal/openapi"
	"IdentityX/internal/setup"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"lib/crypto"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"

	"github.com/go-chi/chi/v5"
	"resty.dev/v3"
)

// Build wires IdentityX on the modules main lists (postgres, email, jobs).
// IdentityX issues the tokens, so it builds its own auth primitives rather
// than listing the identityx module. The schema is never migrated here —
// `just migrate identityx` owns it.
func Build(cfg config.Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		q := sqlc.New(d.DB)
		actorsRepo := actors.NewRepo(q)
		apiKeysRepo := api_keys.NewRepo(q)
		authnRepo := authn.NewRepo(q) // also the external identities
		actionTokensRepo := action_tokens.NewRepo(q)
		blacklistRepo := blacklist.NewRepo(q)
		cryptoKeysRepo := crypto_keys.NewRepo(q)
		emailTemplatesRepo := email_templates.NewRepo(q)
		invitationsRepo := invitations.NewRepo(q)
		notificationsRepo := notifications.NewRepo(q)
		organizationsRepo := organizations.NewRepo(q)
		oauthProvidersRepo := oauth_providers.NewRepo(q) // also the login states
		platformRolesRepo := platform_roles.NewRepo(q)
		profileSchemasRepo := profile_schemas.NewRepo(q)
		profilesRepo := profiles.NewRepo(q)
		projectsRepo := projects.NewRepo(q)
		tosRepo := tos.NewRepo(q)

		// Rotation starts one interval before a key expires, so an interval
		// as long as the lifetime would rotate every key on every run.
		if cfg.RotateKeysJobDuration >= cfg.KeyLifetime {
			return fmt.Errorf("ROTATE_KEYS_JOB_DURATION (%s) must be shorter than IDENTITY_X_KEY_LIFETIME (%s)",
				cfg.RotateKeysJobDuration, cfg.KeyLifetime)
		}

		// The master key seals every private key and OAuth secret at rest.
		vault, err := crypto.NewVault(cfg.EncryptionKey)
		if err != nil {
			return fmt.Errorf("ENCRYPTION_KEY: %w", err)
		}

		actionTokens := tokens.NewActionTokenManager(actionTokensRepo, []byte(cfg.HmacSecret), tokens.ActionTokenConfig{
			VerifyTTL: cfg.EmailVerifyTokenTTL,
			ResetTTL:  cfg.EmailResetTokenTTL,
		})

		// The Key-lifecycle module owns provisioning, rotation and
		// retirement of every scope's keys: KeyLifetime stamps the expiry,
		// RefreshTokenLifetime is the retiring grace period,
		// RotateKeysJobDuration the proactive lead window and job interval.
		var tokensMgrRef atomic.Pointer[tokens.Manager]
		announce := announceJWKSChange(d.Jobs)
		keysMgr := keys.NewManager(cryptoKeysRepo, projectsRepo, keys.Config{
			KeyLifetime:    cfg.KeyLifetime,
			RefreshTTL:     cfg.RefreshTokenLifetime,
			RotateInterval: cfg.RotateKeysJobDuration,
			Vault:          vault,
		}, keys.WithOnChange(func(ctx context.Context) {
			if tm := tokensMgrRef.Load(); tm != nil {
				tm.InvalidateKeyCache()
			}
			announce(ctx)
		}), keys.WithTx(d.Tx))

		// Jobs are served before the keys are checked: a key EnsureAll
		// creates or rotates at boot is announced through a job, and an
		// enqueue before Serve is dropped, which left the Worker's cached
		// JWKS without the new key.
		dns := domains.NewDoH(cfg.DomainDoHURL)

		d.Jobs.Serve(jobs.Registry(jobs.Deps{
			Queries:      q,
			Tx:           d.Tx,
			ActionTokens: actionTokens,
			Keys:         keysMgr,
			Email:        d.Email,
			Projects:     projectsRepo,
			DNS:          dns,
		}), jobs.Periodic(cfg.RotateKeysJobDuration)...)

		// Every scope has keys before the router accepts traffic; the
		// periodic RotateKeys job keeps them fresh afterwards.
		err = keysMgr.EnsureAll(ctx)
		if err != nil {
			return fmt.Errorf("ensure crypto keys: %w", err)
		}
		err = keysMgr.CheckMasterKey(ctx)
		if err != nil {
			return err
		}

		tokensMgr := tokens.NewManager(cryptoKeysRepo, blacklistRepo, actorsRepo, projectsRepo, tokens.Config{
			Issuer:     cfg.Issuer,
			AccessTTL:  cfg.AccessTokenLifetime,
			RefreshTTL: cfg.RefreshTokenLifetime,
			Vault:      vault,
		}, tokens.WithTx(d.Tx), tokens.WithKeys(keysMgr))
		tokensMgrRef.Store(tokensMgr)

		// Setup is complete once any actor exists.
		setupState := setup.NewState(q.HasAnyActor)

		authzSvc := authz.New(organizationsRepo, projectsRepo, platformRolesRepo)
		sender := emails.NewSender(actionTokens, cfg.AppURL, cfg.AppName, d.Jobs)
		tosNotifier := emails.NewTosNotifier(d.Jobs, cfg.AppURL, cfg.AppName)
		tosOps := tos.New(tos.Deps{
			Tos: tosRepo, Projects: projectsRepo, Actors: actorsRepo, Authz: authzSvc, Notifier: tosNotifier,
		})
		invitationsOps := invitations.New(invitations.Deps{
			Invitations: invitationsRepo, Notifications: notificationsRepo, Orgs: organizationsRepo, Projects: projectsRepo,
			Actors: actorsRepo, Profiles: profilesRepo, Authz: authzSvc, Jobs: d.Jobs, Tx: d.Tx,
			AppURL: cfg.AppURL, AppName: cfg.AppName,
		})
		ops := operations{
			actors: actors.New(actors.Deps{Actors: actorsRepo, Export: actorsRepo, Profiles: profilesRepo, Projects: projectsRepo, Authz: authzSvc}),
			apiKeys: api_keys.New(api_keys.Deps{
				HmacSecret: []byte(cfg.HmacSecret), Actors: actorsRepo, APIKeys: apiKeysRepo,
				Projects: projectsRepo, Authz: authzSvc, Tx: d.Tx,
			}),
			authn: authn.New(authn.Deps{
				Actors: actorsRepo, Projects: projectsRepo, Orgs: organizationsRepo, PlatformRoles: platformRolesRepo, EmailChanges: authn.NewEmailChangeRepo(q),
				Tokens: tokensMgr, ActionTokens: actionTokens, EmailSender: sender, Tos: tosOps, Invitations: invitationsOps, SetupState: setupState, Tx: d.Tx,
				DisableLoginLimit: cfg.DisableRateLimit,
			}),
			emailTemplates: email_templates.New(email_templates.Deps{Templates: emailTemplatesRepo, Authz: authzSvc}),
			invitations:    invitationsOps,
			notifications:  notifications.New(notifications.Deps{Notifications: notificationsRepo}),
			oauthProviders: oauth_providers.New(oauth_providers.Deps{
				Providers: oauthProvidersRepo, LoginStates: oauthProvidersRepo, Projects: projectsRepo,
				External: authnRepo, Actors: actorsRepo, Authz: authzSvc, Tokens: tokensMgr, Tos: tosOps,
				Invitations: invitationsOps,
				Client:      resty.New().SetTimeout(15 * time.Second), Tx: d.Tx, Vault: vault,
				Meta: oauth.NewRegistry(map[string]string{
					"google": cfg.GoogleRedirectURI,
					"github": cfg.GithubRedirectURI,
				}),
				PlatformCreds: map[string]oauth.Credentials{
					"google": {ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret},
					"github": {ClientID: cfg.GithubClientID, ClientSecret: cfg.GithubClientSecret},
				},
			}),
			organizations: organizations.New(organizations.Deps{
				Actors: actorsRepo, Orgs: organizationsRepo, Profiles: profilesRepo, Schemas: profileSchemasRepo, Authz: authzSvc, Tx: d.Tx,
			}),
			profileSchemas: profile_schemas.New(profile_schemas.Deps{Schemas: profileSchemasRepo, Projects: projectsRepo, Authz: authzSvc}),
			profiles: profiles.New(profiles.Deps{
				Profiles: profilesRepo, Schemas: profileSchemasRepo, Actors: actorsRepo, Authz: authzSvc,
			}),
			projects: projects.New(projects.Deps{
				Projects: projectsRepo, Orgs: organizationsRepo, Actors: actorsRepo, Keys: keysMgr, Authz: authzSvc, Tx: d.Tx,
				Domains: projectsRepo, DNS: dns,
			}),
			tos: tosOps,
		}

		err = syncEmbeddedDefaults(ctx, ops)
		if err != nil {
			return err
		}

		d.KeyProject = ops.apiKeys.KeyProject
		auths := authenticators(tokensMgr, ops.apiKeys)
		chains, err := d.Chains(authPrimitives(auths, authzSvc))
		if err != nil {
			return err
		}
		err = wrapChains(chains, setupState, actorHasPassword(actorsRepo), auths)
		if err != nil {
			return err
		}
		openapi.Mount(r, serverFrom(ops), chains)
		return nil
	}
}

// syncEmbeddedDefaults brings the profile schemas embedded in the binary into
// the database. The embedded platform terms stay out of it on purpose: they
// are placeholder text, and publishing them emails every platform user.
func syncEmbeddedDefaults(ctx context.Context, ops operations) error {
	err := ops.profiles.SyncOrganizationSchema(ctx)
	if err != nil {
		return fmt.Errorf("sync organization profile schema: %w", err)
	}
	err = ops.profiles.SyncPlatformProfileSchema(ctx)
	if err != nil {
		return fmt.Errorf("sync platform actor profile schema: %w", err)
	}
	return nil
}

// wrapChains adds IdentityX's own middlewares to the spec chains, in order:
// the setup guard (before authentication), the password-setup gate (after
// it), and optional authentication on the public profile routes (after the
// gate, so those stay open to a caller without a password).
func wrapChains(chains map[string][]func(http.Handler) http.Handler, st *setup.State, hasPassword passwordChecker, auths httpserver.Authenticators) error {
	err := guardSetup(chains, st)
	if err != nil {
		return err
	}
	err = gatePasswordSetup(chains, hasPassword)
	if err != nil {
		return err
	}
	return attachOptionalAuth(chains, auths)
}

// announceJWKSChange tells whoever caches the JWKS that the keys changed: on
// Cloudflare the Worker in front of the container drops its copy. In-process
// nothing caches it. Build serves the jobs before any key can change, so a
// failed enqueue is a real loss: the Worker can keep the old key list for up
// to a week, and other APIs refuse tokens signed with the new key.
func announceJWKSChange(j backend.Jobs) func(context.Context) {
	return func(ctx context.Context) {
		err := j.Enqueue(ctx, jobs.JWKSChangedArgs{})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "could not announce a JWKS change; the Worker's cached JWKS is stale", telemetry.Err(err))
		}
	}
}
