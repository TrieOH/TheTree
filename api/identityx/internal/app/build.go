package app

import (
	"context"
	"fmt"
	"reflect"
	"sync/atomic"
	"time"

	"IdentityX/gen/db"
	"IdentityX/gen/openapi"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/botcheck"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/config"
	"IdentityX/internal/domains"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/email_templates"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/oauth_providers"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/reports"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/keys"
	"IdentityX/internal/profileschemas"
	"IdentityX/internal/sessiongate"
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
		queries := db.NewDB(d.DB)

		err := checkLifetimes(cfg)
		if err != nil {
			return err
		}

		// Every feature records through the one audit log.
		auditLog := audit.New(queries, d.Jobs)

		vault, hasher, err := fromMasterKey(cfg.EncryptionKey)
		if err != nil {
			return err
		}

		actionTokens := tokens.NewActionTokenManager(queries, []byte(cfg.HmacSecret), tokens.ActionTokenConfig{
			VerifyTTL: cfg.EmailVerifyTokenTTL,
			ResetTTL:  cfg.EmailResetTokenTTL,
		})

		keysMgr, useTokens := newKeys(cfg, d, queries, vault)

		authzSvc := authz.New(queries)
		verificationOps := verification.New(verification.Deps{
			DB: queries, ActionTokens: actionTokens, Authz: authzSvc, Audit: auditLog, Jobs: d.Jobs, AppName: cfg.AppName, AppURL: cfg.AppURL,
		})
		legalOps := legal_documents.New(legal_documents.Deps{
			DB: queries, Authz: authzSvc, Hasher: hasher, Audit: auditLog, Verification: verificationOps, Jobs: d.Jobs, Required: cfg.LegalAcceptanceRequired,
		})

		// Jobs are served before keysMgr.Start: a key created or rotated at
		// boot is announced through a job, and an enqueue before Serve is
		// dropped, which left the Worker's cached JWKS without the new key.
		dns := domains.NewDoH(cfg.DomainDoHURL)

		d.Jobs.Serve(jobs.Registry(jobs.Deps{
			DB: queries, ActionTokens: actionTokens, Keys: keysMgr, Email: d.Email, DNS: dns, Audit: auditLog, Hasher: hasher,
			Legal: legalOps, Verification: verificationOps, Jobs: d.Jobs, AppURL: cfg.AppURL, AppName: cfg.AppName,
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

		gate := sessiongate.New(sessiongate.Deps{
			Projects: legalOps, Limit: verificationOps, DB: queries, Hasher: hasher, Tokens: actionTokens, ContactEmail: cfg.ContactEmail,
		})
		tokensMgr := tokens.NewManager(queries, tokens.Config{
			Issuer:     cfg.Issuer,
			AccessTTL:  cfg.AccessTokenLifetime,
			RefreshTTL: cfg.RefreshTokenLifetime,
			Vault:      vault,
		}, tokens.WithKeys(keysMgr), tokens.WithLegalDeadlines(legalOps), tokens.WithSessionGate(gate))
		useTokens(tokensMgr)

		// Setup is complete once any actor exists.
		setupState := loaded.setupState(queries.HasAnyActor)

		// The batch wrote these schemas, so nothing has to read them.
		schemas := profileschemas.NewStore(queries)
		schemas.Keep(loaded.orgSchema)
		schemas.Keep(loaded.platformSchema)
		loaded.recordSchemas(audit.AsSystem(ctx), auditLog)

		sender := emails.NewSender(actionTokens, cfg.AppURL, cfg.AppName, d.Jobs)
		invitationsOps := invitations.New(invitations.Deps{
			DB: queries, Authz: authzSvc, Audit: auditLog, Jobs: d.Jobs, AppURL: cfg.AppURL, AppName: cfg.AppName,
		})
		transfersOps := transfers.New(transfers.Deps{
			DB: queries, Legal: legalOps, Authz: authzSvc, Audit: auditLog, Verification: verificationOps,
		})
		apiKeys := api_keys.New(api_keys.Deps{HmacSecret: []byte(cfg.HmacSecret), DB: queries, Authz: authzSvc, Audit: auditLog})
		ops := operations{
			actors:   actors.New(actors.Deps{DB: queries, Authz: authzSvc, Audit: auditLog, Gate: gate}),
			apiKeys:  apiKeys,
			auditLog: audit_log.New(audit_log.Deps{DB: queries, Authz: authzSvc}),
			authn: authn.New(authn.Deps{
				DB: queries, Tokens: tokensMgr, ActionTokens: actionTokens, EmailSender: sender, Legal: legalOps, Gate: gate, Invitations: invitationsOps,
				SetupState: setupState, Audit: auditLog, APIKeys: apiKeys, DisableLoginLimit: cfg.DisableRateLimit,
			}),
			emailTemplates: email_templates.New(email_templates.Deps{DB: queries, Authz: authzSvc, Audit: auditLog}),
			invitations:    invitationsOps,
			legalDocuments: legalOps,
			moderation: moderation.New(moderation.Deps{
				DB: queries, Authz: authzSvc, Hasher: hasher, Transfers: transfersOps, Invitations: invitationsOps, APIKeys: apiKeys,
				Audit: auditLog, Jobs: d.Jobs, AppName: cfg.AppName, ContactEmail: cfg.ContactEmail,
			}),
			notifications: notifications.New(notifications.Deps{DB: queries}),
			oauthProviders: oauth_providers.New(oauth_providers.Deps{
				DB: queries, Authz: authzSvc, Tokens: tokensMgr, Gate: gate, Invitations: invitationsOps, Audit: auditLog,
				Client: resty.New().SetTimeout(15 * time.Second), Vault: vault,
				Meta:          oauth.NewRegistry(map[string]string{"google": cfg.GoogleRedirectURI, "github": cfg.GithubRedirectURI}),
				PlatformCreds: platformCredentials(cfg),
			}),
			organizations:  organizations.New(organizations.Deps{DB: queries, Schemas: schemas, Authz: authzSvc, Audit: auditLog, Transfers: transfersOps, APIKeys: apiKeys}),
			profileSchemas: profile_schemas.New(profile_schemas.Deps{Schemas: schemas, Authz: authzSvc, Audit: auditLog}),
			profiles:       profiles.New(profiles.Deps{DB: queries, Schemas: schemas, Authz: authzSvc}),
			projects: projects.New(projects.Deps{
				Keys: keysMgr, DB: queries, Authz: authzSvc, Audit: auditLog, Legal: legalOps, Transfers: transfersOps, Vault: vault, DNS: dns,
				Verification: verificationOps, APIKeys: apiKeys,
			}),
			reports:      reports.New(reports.Deps{DB: queries, Authz: authzSvc, Audit: auditLog, BotCheck: botcheck.New(cfg.TurnstileSecretKey)}),
			transfers:    transfersOps,
			verification: verificationOps,
		}
		err = requireWiring(ops)
		if err != nil {
			return err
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
		// Publish the platform's legal documents that left draft.
		err = legalOps.SyncPlatformDocuments(audit.AsSystem(ctx))
		if err != nil {
			return err
		}

		d.KeyProject = ops.apiKeys.KeyProject
		auths := authenticators(tokensMgr, ops.apiKeys)
		chains, err := d.Chains(authPrimitives(auths, authzSvc))
		if err != nil {
			return err
		}
		err = httpserver.AddGuards(chains, guards(setupState, queries, legalOps.CheckAccess, auths)...)
		if err != nil {
			return err
		}
		// After the guards: the data access token gets its own way in to the two
		// routes that take it, past them.
		err = acceptDataAccess(chains, dataAccessOpener(actionTokens, tokensMgr, queries))
		if err != nil {
			return err
		}
		openapi.Mount(r.With(clientinfo.Middleware), serverFrom(ops), chains)
		return nil
	}
}

// platformCredentials are IdentityX's own OAuth logins.
func platformCredentials(cfg config.Config) map[string]oauth.Credentials {
	return map[string]oauth.Credentials{
		"google": {ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret},
		"github": {ClientID: cfg.GithubClientID, ClientSecret: cfg.GithubClientSecret},
	}
}

// newKeys builds the Key-lifecycle module, which owns provisioning, rotation
// and retirement of every scope's keys. The token manager comes later, and
// drops its cached keys whenever they change.
func newKeys(cfg config.Config, d *backend.Deps, queries *db.DB, vault *crypto.Vault) (mgr *keys.Manager, useTokens func(*tokens.Manager)) {
	var tokensMgrRef atomic.Pointer[tokens.Manager]
	announce := announceJWKSChange(d.Jobs)
	mgr = keys.NewManager(queries, keys.Config{
		KeyLifetime:    cfg.KeyLifetime,
		RefreshTTL:     cfg.RefreshTokenLifetime,
		RotateInterval: cfg.RotateKeysJobDuration,
		Vault:          vault,
	}, keys.WithOnChange(func(ctx context.Context) {
		if tm := tokensMgrRef.Load(); tm != nil {
			tm.InvalidateKeyCache()
		}
		announce(ctx)
	}))
	return mgr, tokensMgrRef.Store
}

// fromMasterKey builds what comes from the master key: the vault, which seals
// every private key and OAuth secret at rest, and the hasher of the emails on
// records that outlive an account.
func fromMasterKey(key string) (*crypto.Vault, *keyedhash.Hasher, error) {
	vault, err := crypto.NewVault(key)
	if err != nil {
		return nil, nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	hasher, err := keyedhash.New(key)
	if err != nil {
		return nil, nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	return vault, hasher, nil
}

// checkLifetimes refuses a rotation interval as long as a key's lifetime:
// rotation starts one interval before a key expires, so every run would
// rotate every key. It also refuses an access token that outlives a legal
// notice: one signed before a version was published would carry no deadline
// for it, and pass the legal gate after the deadline.
func checkLifetimes(cfg config.Config) error {
	if cfg.RotateKeysJobDuration >= cfg.KeyLifetime {
		return fmt.Errorf("ROTATE_KEYS_JOB_DURATION (%s) must be shorter than IDENTITY_X_KEY_LIFETIME (%s)",
			cfg.RotateKeysJobDuration, cfg.KeyLifetime)
	}
	if cfg.AccessTokenLifetime >= legal_documents.NoticePeriod {
		return fmt.Errorf("ACCESS_TOKEN_LIFETIME (%s) must be shorter than the notice of a legal document (%s)",
			cfg.AccessTokenLifetime, legal_documents.NoticePeriod)
	}
	return nil
}

// requireWiring fails the boot when a feature lacks what does nothing while
// it's nil: the audit log, which would lose every entry of that feature
// without a sign, the verification, which wouldn't hear of its changes, or the
// API keys, where one it revoked would go on for a while.
func requireWiring(ops operations) error {
	v := reflect.ValueOf(ops)
	for i := range v.NumField() {
		feature := v.Field(i)
		if feature.IsNil() {
			continue
		}
		for _, name := range []string{"Audit", "Verification", "APIKeys"} {
			dep := feature.Elem().FieldByName(name)
			if dep.IsValid() && dep.IsNil() {
				return fmt.Errorf("the %s feature lacks %s: set it in its Deps", v.Type().Field(i).Name, name)
			}
		}
	}
	return nil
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
