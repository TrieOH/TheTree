package app

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"IdentityX/gen/db"
	queued "IdentityX/gen/jobs"
	"IdentityX/gen/openapi"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/domains"
	"IdentityX/internal/features/emails"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/keys"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/members"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/oauth_providers"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/reports"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/jobs"
	"IdentityX/internal/rules/authz"
	memberrules "IdentityX/internal/rules/members"
	"IdentityX/internal/rules/signin"
	"IdentityX/models"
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
func Build(cfg Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		queries := db.NewDB(d.DB)

		err := checkLifetimes(cfg)
		if err != nil {
			return err
		}

		// Every feature records through the one audit log, and queues its jobs
		// on the one queue.
		auditLog, queue := audit_log.NewLog(queries, d.Jobs), queued.NewQueue(d.Jobs)

		vault, hasher, err := fromMasterKey(cfg.EncryptionKey)
		if err != nil {
			return err
		}

		// Every scope has keys before the router accepts traffic; the daily
		// keys.rotate keeps them fresh afterwards.
		keysMgr := newKeys(cfg, queue, queries, vault)
		loaded, err := loadStartup(ctx, d.DB, keysMgr.SweepBefore())
		if err != nil {
			return err
		}
		err = keysMgr.Start(ctx, loaded.keys)
		if err != nil {
			return fmt.Errorf("ensure crypto keys: %w", err)
		}
		// Setup is complete once any actor exists.
		setupState := loaded.setupState(queries.HasAnyActor)
		loaded.recordSchemas(audit_log.AsSystem(ctx), auditLog)

		actionTokens := sessions.NewActionTokenManager(queries, []byte(cfg.HmacSecret), sessions.ActionTokenConfig{
			VerifyTTL: cfg.EmailVerifyTokenTTL,
			ResetTTL:  cfg.EmailResetTokenTTL,
		})

		authzSvc := authz.New(queries)
		memberRules := memberrules.New(queries, authzSvc)

		verificationOps := verification.New(verification.Deps{
			DB: queries, ActionTokens: actionTokens, Authz: authzSvc, Audit: auditLog, Queue: queue, AppName: cfg.AppName, AppURL: cfg.AppURL,
		})
		legalOps := legal_documents.New(legal_documents.Deps{
			DB: queries, Authz: authzSvc, Hasher: hasher, Audit: auditLog, Verification: verificationOps, Queue: queue,
			Email: d.Email, AppName: cfg.AppName, AppURL: cfg.AppURL, Required: cfg.LegalAcceptanceRequired,
		})

		signInRules := signin.New(signin.Deps{Projects: legalOps, DB: queries, Hasher: hasher, ContactEmail: cfg.ContactEmail})
		gate := sessions.NewGate(signInRules, actionTokens)
		tokensMgr := sessions.NewManager(queries, sessions.Config{
			Issuer:     cfg.Issuer,
			AccessTTL:  cfg.AccessTokenLifetime,
			RefreshTTL: cfg.RefreshTokenLifetime,
			Vault:      vault,
		}, sessions.WithKeys(keysMgr), sessions.WithLegalDeadlines(legalOps), sessions.WithSessionGate(gate))

		invitationsOps := invitations.New(invitations.Deps{
			DB: queries, Authz: authzSvc, Members: memberRules, Audit: auditLog, Queue: queue, AppURL: cfg.AppURL, AppName: cfg.AppName,
		})
		transfersOps := transfers.New(transfers.Deps{
			DB: queries, Legal: legalOps, Authz: authzSvc, Audit: auditLog, Verification: verificationOps,
		})
		ops := operations{
			actors:   actors.New(actors.Deps{DB: queries, Authz: authzSvc, Audit: auditLog, SignIn: signInRules, Verification: verificationOps}),
			apiKeys:  api_keys.New(api_keys.Deps{HmacSecret: []byte(cfg.HmacSecret), DB: queries, Authz: authzSvc, Audit: auditLog}),
			auditLog: audit_log.New(audit_log.Deps{DB: queries, Authz: authzSvc}),
			authn: authn.New(authn.Deps{
				DB: queries, Tokens: tokensMgr, ActionTokens: actionTokens, EmailSender: emails.NewSender(actionTokens, cfg.AppURL, cfg.AppName, queue),
				Legal: legalOps, Gate: gate, SignIn: signInRules, Verification: verificationOps, Invitations: invitationsOps,
				SetupState: setupState, Audit: auditLog, DisableLoginLimit: cfg.DisableRateLimit,
			}),
			domains:        domains.New(domains.Deps{DB: queries, Authz: authzSvc, Audit: auditLog, DNS: domains.NewDoH(cfg.DomainDoHURL), Verification: verificationOps, Queue: queue}),
			emails:         emails.New(emails.Deps{DB: queries, Authz: authzSvc, Audit: auditLog, Email: d.Email}),
			invitations:    invitationsOps,
			keys:           keys.New(keys.Deps{DB: queries, Manager: keysMgr}),
			legalDocuments: legalOps,
			members:        members.New(members.Deps{DB: queries, Authz: authzSvc, Rules: memberRules, Audit: auditLog}),
			moderation: moderation.New(moderation.Deps{
				DB: queries, Authz: authzSvc, Hasher: hasher, Transfers: transfersOps, Invitations: invitationsOps,
				Audit: auditLog, Queue: queue, AppName: cfg.AppName, ContactEmail: cfg.ContactEmail,
			}),
			notifications: notifications.New(notifications.Deps{DB: queries}),
			oauthProviders: oauth_providers.New(oauth_providers.Deps{
				DB: queries, Authz: authzSvc, Tokens: tokensMgr, Gate: gate, SignIn: signInRules, Verification: verificationOps,
				Invitations: invitationsOps, Audit: auditLog,
				Client: resty.New().SetTimeout(15 * time.Second), Vault: vault,
				Meta:          oauth.NewRegistry(map[string]string{"google": cfg.GoogleRedirectURI, "github": cfg.GithubRedirectURI}),
				PlatformCreds: platformCredentials(cfg),
			}),
			organizations:  organizations.New(organizations.Deps{DB: queries, Authz: authzSvc, Members: memberRules, Audit: auditLog, Transfers: transfersOps}),
			profileSchemas: profile_schemas.New(profile_schemas.Deps{DB: queries, Authz: authzSvc, Audit: auditLog}),
			profiles:       profiles.New(profiles.Deps{DB: queries, Authz: authzSvc}),
			projects: projects.New(projects.Deps{
				Keys: keysMgr, DB: queries, Authz: authzSvc, Members: memberRules, Audit: auditLog, Legal: legalOps, Transfers: transfersOps, Vault: vault,
				Verification: verificationOps,
			}),
			reports:      reports.New(reports.Deps{DB: queries, Authz: authzSvc, Audit: auditLog, BotCheck: reports.NewBotCheck(cfg.TurnstileSecretKey)}),
			sessions:     sessions.New(sessions.Deps{DB: queries, Tokens: tokensMgr, Legal: legalOps, Audit: auditLog}),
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
		err = legalOps.SyncPlatformDocuments(audit_log.AsSystem(ctx))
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
		srv := serverFrom(ops)
		eraser := jobs.NewEraser(jobs.Deps{DB: queries, Audit: auditLog, Hasher: hasher, Queue: queue})
		err = d.Jobs.Start(srv, eraser, auditLog)
		if err != nil {
			return err
		}
		openapi.Mount(r, srv, chains)
		return nil
	}
}

// platformCredentials are IdentityX's own OAuth logins.
func platformCredentials(cfg Config) map[string]oauth.Credentials {
	return map[string]oauth.Credentials{
		"google": {ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret},
		"github": {ClientID: cfg.GithubClientID, ClientSecret: cfg.GithubClientSecret},
	}
}

// newKeys builds the key manager, which owns the provisioning, rotation and
// retirement of every scope's keys. Whoever caches the published keys hears of
// a change. If that can't be queued it's a real loss: the Worker can keep the
// old list for up to a week, and other APIs refuse tokens signed with the new
// key.
func newKeys(cfg Config, queue *queued.Queue, queries *db.DB, vault *crypto.Vault) *keys.Manager {
	return keys.NewManager(queries, keys.Config{
		KeyLifetime:    cfg.KeyLifetime,
		RefreshTTL:     cfg.RefreshTokenLifetime,
		RotateInterval: cfg.RotateKeysJobDuration,
		Vault:          vault,
	}, keys.WithOnChange(func(ctx context.Context) {
		err := queue.Signal(ctx, keys.Changed{})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "could not announce a JWKS change; the Worker's cached JWKS is stale", telemetry.Err(err))
		}
	}))
}

// fromMasterKey builds what comes from the master key: the vault, which seals
// every private key and OAuth secret at rest, and the hasher of the emails on
// records that outlive an account.
func fromMasterKey(key string) (*crypto.Vault, *crypto.Hasher, error) {
	vault, err := crypto.NewVault(key)
	if err != nil {
		return nil, nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	hasher, err := crypto.NewHasher(key, models.PersonHashLabel)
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
func checkLifetimes(cfg Config) error {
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
// without a sign, or the verification, which wouldn't hear of its changes.
func requireWiring(ops operations) error {
	v := reflect.ValueOf(ops)
	for i := range v.NumField() {
		feature := v.Field(i)
		if feature.IsNil() {
			continue
		}
		for _, name := range []string{"Audit", "Verification"} {
			dep := feature.Elem().FieldByName(name)
			if dep.IsValid() && dep.IsNil() {
				return fmt.Errorf("the %s feature lacks %s: set it in its Deps", v.Type().Field(i).Name, name)
			}
		}
	}
	return nil
}
