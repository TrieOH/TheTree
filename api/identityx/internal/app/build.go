package app

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"IdentityX/internal/authz"
	"IdentityX/internal/config"
	"IdentityX/internal/domains"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/email_templates"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/oauth_providers"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/tos"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keys"
	"IdentityX/internal/openapi"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"lib/crypto"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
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
		db := sqlc.NewDB(d.DB)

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

		actionTokens := tokens.NewActionTokenManager(db, []byte(cfg.HmacSecret), tokens.ActionTokenConfig{
			VerifyTTL: cfg.EmailVerifyTokenTTL,
			ResetTTL:  cfg.EmailResetTokenTTL,
		})

		// Breaks the init cycle: keysMgr must start before tokensMgr is created,
		// but keysMgr's onChange hook invalidates tokensMgr's key cache.
		var tokensMgrRef atomic.Pointer[tokens.Manager]
		announce := announceJWKSChange(d.Jobs)
		keysMgr := keys.NewManager(db, keys.Config{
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

		// Jobs are served before keysMgr.Start: a key created or rotated at
		// boot is announced through a job, and an enqueue before Serve is
		// dropped, which left the Worker's cached JWKS without the new key.
		dns := domains.NewDoH(cfg.DomainDoHURL)

		d.Jobs.Serve(jobs.Registry(jobs.Deps{
			DB: db, Tx: d.Tx, ActionTokens: actionTokens, Keys: keysMgr, Email: d.Email, DNS: dns,
		}), jobs.Periodic(cfg.RotateKeysJobDuration)...)

		loaded, err := loadStartup(ctx, d.DB, keysMgr.SweepBefore())
		if err != nil {
			return err
		}

		// Every scope has keys before the router accepts traffic; the
		// periodic RotateKeys job keeps them fresh afterwards.
		err = keysMgr.Start(ctx, loaded.keys)
		if err != nil {
			return fmt.Errorf("ensure crypto keys: %w", err)
		}

		tokensMgr := tokens.NewManager(db, tokens.Config{
			Issuer:     cfg.Issuer,
			AccessTTL:  cfg.AccessTokenLifetime,
			RefreshTTL: cfg.RefreshTokenLifetime,
			Vault:      vault,
		}, tokens.WithTx(d.Tx), tokens.WithKeys(keysMgr))
		tokensMgrRef.Store(tokensMgr)

		// Setup is complete once any actor exists.
		setupState := loaded.setupState(db.HasAnyActor)

		// The batch wrote these schemas, so nothing has to read them. It leaves
		// the embedded platform terms out on purpose: they are placeholder text,
		// and publishing them emails every platform user.
		schemas := profileschemas.NewStore(db)
		schemas.Keep(loaded.orgSchema)
		schemas.Keep(loaded.platformSchema)

		authzSvc := authz.New(db)
		sender := emails.NewSender(actionTokens, cfg.AppURL, cfg.AppName, d.Jobs)
		tosOps := tos.New(tos.Deps{DB: db, Authz: authzSvc, Notifier: emails.NewTosNotifier(d.Jobs, cfg.AppURL, cfg.AppName)})
		invitationsOps := invitations.New(invitations.Deps{
			DB: db, Authz: authzSvc, Jobs: d.Jobs, Tx: d.Tx, AppURL: cfg.AppURL, AppName: cfg.AppName,
		})
		ops := operations{
			actors:  actors.New(actors.Deps{DB: db, Authz: authzSvc}),
			apiKeys: api_keys.New(api_keys.Deps{HmacSecret: []byte(cfg.HmacSecret), DB: db, Authz: authzSvc}),
			authn: authn.New(authn.Deps{
				DB: db, Tokens: tokensMgr, ActionTokens: actionTokens, EmailSender: sender, Tos: tosOps, Invitations: invitationsOps,
				SetupState: setupState, Tx: d.Tx, DisableLoginLimit: cfg.DisableRateLimit,
			}),
			emailTemplates: email_templates.New(email_templates.Deps{DB: db, Authz: authzSvc}),
			invitations:    invitationsOps,
			notifications:  notifications.New(notifications.Deps{DB: db}),
			oauthProviders: oauth_providers.New(oauth_providers.Deps{
				DB: db, Authz: authzSvc, Tokens: tokensMgr, Tos: tosOps, Invitations: invitationsOps,
				Client: resty.New().SetTimeout(15 * time.Second), Tx: d.Tx, Vault: vault,
				Meta: oauth.NewRegistry(map[string]string{
					"google": cfg.GoogleRedirectURI,
					"github": cfg.GithubRedirectURI,
				}),
				PlatformCreds: map[string]oauth.Credentials{
					"google": {ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret},
					"github": {ClientID: cfg.GithubClientID, ClientSecret: cfg.GithubClientSecret},
				},
			}),
			organizations:  organizations.New(organizations.Deps{DB: db, Schemas: schemas, Authz: authzSvc, Tx: d.Tx}),
			profileSchemas: profile_schemas.New(profile_schemas.Deps{Schemas: schemas, Authz: authzSvc}),
			profiles:       profiles.New(profiles.Deps{DB: db, Schemas: schemas, Authz: authzSvc}),
			projects:       projects.New(projects.Deps{Keys: keysMgr, DB: db, Authz: authzSvc, Tx: d.Tx, DNS: dns}),
			tos:            tosOps,
		}

		// Move the profiles behind the schemas the batch just synced.
		err = ops.profiles.MigrateOrgProfiles(ctx, &loaded.orgSchema, loaded.orgProfilesBehind)
		if err != nil {
			return err
		}
		err = ops.profiles.MigratePlatformProfiles(ctx, &loaded.platformSchema, loaded.platformProfilesBehind)
		if err != nil {
			return err
		}

		d.KeyProject = ops.apiKeys.KeyProject
		auths := authenticators(tokensMgr, ops.apiKeys)
		chains, err := d.Chains(authPrimitives(auths, authzSvc))
		if err != nil {
			return err
		}
		err = httpserver.AddGuards(chains, guards(setupState, db, auths)...)
		if err != nil {
			return err
		}
		openapi.Mount(r, serverFrom(ops), chains)
		return nil
	}
}

// announceJWKSChange tells whoever caches the JWKS that the keys changed: on
// Cloudflare the Worker in front of the container drops its copy. In-process
// nothing caches it. Build serves the jobs before any key can change, so a
// failed enqueue is a real loss: the Worker can keep the old key list for up
// to a week, and other APIs refuse tokens signed with the new key.
func announceJWKSChange(j backend.Jobs) func(context.Context) {
	return func(ctx context.Context) {
		err := j.Enqueue(ctx, libjobs.New(jobs.JWKSChanged, nil))
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "could not announce a JWKS change; the Worker's cached JWKS is stale", telemetry.Err(err))
		}
	}
}
