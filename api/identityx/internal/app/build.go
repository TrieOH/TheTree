package app

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"sync/atomic"
	"time"

	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/botcheck"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/config"
	"IdentityX/internal/domains"
	"IdentityX/internal/emails"
	"IdentityX/internal/features/action_tokens"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/blacklist"
	"IdentityX/internal/features/crypto_keys"
	"IdentityX/internal/features/email_templates"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/oauth_providers"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/platform_roles"
	"IdentityX/internal/features/profile_schemas"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/reports"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/keys"
	"IdentityX/internal/openapi"
	"IdentityX/internal/sessiongate"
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
		auditLogRepo := audit_log.NewRepo(q)
		authnRepo := authn.NewRepo(q) // also the external identities
		actionTokensRepo := action_tokens.NewRepo(q)
		blacklistRepo := blacklist.NewRepo(q)
		cryptoKeysRepo := crypto_keys.NewRepo(q)
		emailTemplatesRepo := email_templates.NewRepo(q)
		invitationsRepo := invitations.NewRepo(q)
		legalRepo := legal_documents.NewRepo(q)
		moderationRepo := moderation.NewRepo(q) // also who a ban keeps out
		notificationsRepo := notifications.NewRepo(q)
		organizationsRepo := organizations.NewRepo(q)
		oauthProvidersRepo := oauth_providers.NewRepo(q) // also the login states
		platformRolesRepo := platform_roles.NewRepo(q)
		profileSchemasRepo := profile_schemas.NewRepo(q)
		profilesRepo := profiles.NewRepo(q)
		projectsRepo := projects.NewRepo(q)
		transfersRepo := transfers.NewRepo(q)

		err := checkLifetimes(cfg)
		if err != nil {
			return err
		}

		// Every feature records through the one audit log.
		auditLog := audit.New(auditLogRepo, d.Jobs)

		vault, hasher, err := fromMasterKey(cfg.EncryptionKey)
		if err != nil {
			return err
		}

		actionTokens := tokens.NewActionTokenManager(actionTokensRepo, []byte(cfg.HmacSecret), tokens.ActionTokenConfig{
			VerifyTTL: cfg.EmailVerifyTokenTTL,
			ResetTTL:  cfg.EmailResetTokenTTL,
		})

		keysMgr, useTokens := newKeys(cfg, d, cryptoKeysRepo, projectsRepo, vault)

		authzSvc := authz.New(organizationsRepo, projectsRepo, platformRolesRepo)
		verificationOps := newVerification(cfg, d, q, verification.Deps{
			Contacts: projectsRepo, Projects: projectsRepo, Notifier: moderationRepo, ActionTokens: actionTokens, Authz: authzSvc, Audit: auditLog,
		})
		legalOps, legalMailer := newLegal(cfg, d, legal_documents.Deps{
			Legal: legalRepo, Drafts: legalRepo, Notices: legalRepo, Projects: projectsRepo, Actors: actorsRepo,
			PlatformRoles: platformRolesRepo, Authz: authzSvc, Hasher: hasher, Audit: auditLog, Verification: verificationOps,
		}, emailTemplatesRepo)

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
			Projects:     projectsRepo, DNS: dns,
			Audit: auditLog, Hasher: hasher, LegalMailer: legalMailer, Verification: verificationOps, Jobs: d.Jobs,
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

		gate := sessiongate.New(sessiongate.Deps{
			Projects: legalOps, Limit: verificationOps, Bans: moderationRepo, Hasher: hasher, Tokens: actionTokens, ContactEmail: cfg.ContactEmail,
		})
		tokensMgr := tokens.NewManager(cryptoKeysRepo, blacklistRepo, actorsRepo, projectsRepo, tokens.Config{
			Issuer:     cfg.Issuer,
			AccessTTL:  cfg.AccessTokenLifetime,
			RefreshTTL: cfg.RefreshTokenLifetime,
			Vault:      vault,
		}, tokens.WithTx(d.Tx), tokens.WithKeys(keysMgr), tokens.WithLegalDeadlines(legalOps), tokens.WithSessionGate(gate))
		useTokens(tokensMgr)

		// Setup is complete once any actor exists.
		setupState := setup.NewState(q.HasAnyActor)

		sender := emails.NewSender(actionTokens, cfg.AppURL, cfg.AppName, d.Jobs)
		invitationsOps := invitations.New(invitations.Deps{
			Invitations: invitationsRepo, Notifications: notificationsRepo, Orgs: organizationsRepo, Projects: projectsRepo,
			Actors: actorsRepo, Profiles: profilesRepo, Authz: authzSvc, Audit: auditLog, Jobs: d.Jobs, Tx: d.Tx,
			AppURL: cfg.AppURL, AppName: cfg.AppName,
		})
		transfersOps := transfers.New(transfers.Deps{
			Transfers: transfersRepo, Projects: projectsRepo, Orgs: organizationsRepo, Notifications: notificationsRepo,
			Bans: moderationRepo, Legal: legalOps, Authz: authzSvc, Audit: auditLog, Tx: d.Tx, Verification: verificationOps,
		})
		ops := operations{
			actors: actors.New(actors.Deps{
				Actors: actorsRepo, Export: actorsRepo, AuditLog: auditLogRepo, Profiles: profilesRepo, Projects: projectsRepo,
				Authz: authzSvc, Audit: auditLog, Gate: gate, Tx: d.Tx,
			}),
			apiKeys: api_keys.New(api_keys.Deps{
				HmacSecret: []byte(cfg.HmacSecret), Actors: actorsRepo, APIKeys: apiKeysRepo,
				Projects: projectsRepo, Authz: authzSvc, Audit: auditLog, Tx: d.Tx,
			}),
			auditLog: audit_log.New(audit_log.Deps{Entries: auditLogRepo, Authz: authzSvc}),
			authn: authn.New(authn.Deps{
				Actors: actorsRepo, Projects: projectsRepo, Orgs: organizationsRepo, PlatformRoles: platformRolesRepo, EmailChanges: authn.NewEmailChangeRepo(q),
				Tokens: tokensMgr, ActionTokens: actionTokens, EmailSender: sender, Legal: legalOps, Gate: gate, Invitations: invitationsOps, SetupState: setupState, Audit: auditLog, Tx: d.Tx, DisableLoginLimit: cfg.DisableRateLimit,
			}),
			emailTemplates: email_templates.New(email_templates.Deps{Templates: emailTemplatesRepo, Authz: authzSvc, Audit: auditLog}),
			invitations:    invitationsOps,
			legalDocuments: legalOps,
			moderation: newModeration(cfg, d, moderation.Deps{
				Moderation: moderationRepo, Identities: moderationRepo, Actors: actorsRepo, EmailChanges: authn.NewEmailChangeRepo(q),
				Projects: projectsRepo, PlatformRoles: platformRolesRepo, Authz: authzSvc, Hasher: hasher, Transfers: transfersOps,
				Invitations: invitationsOps, Audit: auditLog,
			}),
			notifications: notifications.New(notifications.Deps{Notifications: notificationsRepo}),
			oauthProviders: oauth_providers.New(oauth_providers.Deps{
				Providers: oauthProvidersRepo, LoginStates: oauthProvidersRepo, Projects: projectsRepo,
				External: authnRepo, Actors: actorsRepo, Authz: authzSvc, Tokens: tokensMgr, Legal: legalOps, Gate: gate,
				Invitations: invitationsOps, Audit: auditLog,
				Client: resty.New().SetTimeout(15 * time.Second), Tx: d.Tx, Vault: vault,
				Meta:          oauth.NewRegistry(map[string]string{"google": cfg.GoogleRedirectURI, "github": cfg.GithubRedirectURI}),
				PlatformCreds: platformCredentials(cfg),
			}),
			organizations: organizations.New(organizations.Deps{
				Actors: actorsRepo, Orgs: organizationsRepo, Profiles: profilesRepo, Schemas: profileSchemasRepo, Authz: authzSvc, Audit: auditLog, Transfers: transfersOps, Tx: d.Tx,
			}),
			profileSchemas: profile_schemas.New(profile_schemas.Deps{Schemas: profileSchemasRepo, Projects: projectsRepo, Authz: authzSvc, Audit: auditLog}),
			profiles: profiles.New(profiles.Deps{
				Profiles: profilesRepo, Schemas: profileSchemasRepo, Actors: actorsRepo, Authz: authzSvc, Audit: auditLog,
			}),
			projects: projects.New(projects.Deps{
				Projects: projectsRepo, Orgs: organizationsRepo, Actors: actorsRepo, Keys: keysMgr, Authz: authzSvc, Audit: auditLog, Tx: d.Tx,
				Domains: projectsRepo, DNS: dns, Directory: projectsRepo, Legal: legalOps, Transfers: transfersOps, Vault: vault, Verification: verificationOps,
			}),
			reports:      newReports(cfg, d, q, authzSvc, auditLog),
			transfers:    transfersOps,
			verification: verificationOps,
		}
		err = prepare(ctx, ops)
		if err != nil {
			return err
		}

		d.KeyProject = ops.apiKeys.KeyProject
		chains, err := buildChains(d, authenticators(tokensMgr, ops.apiKeys), authzSvc, setupState, gates{hasPassword: actorHasPassword(actorsRepo), legal: legalOps.CheckAccess, dataAccess: dataAccessOpener(actionTokens, tokensMgr, actorsRepo)})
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
// and retirement of every scope's keys: KeyLifetime stamps the expiry,
// RefreshTokenLifetime is the retiring grace period, and
// RotateKeysJobDuration the proactive lead window and job interval. The token
// manager comes later, and drops its cached keys whenever they change.
func newKeys(cfg config.Config, d *backend.Deps, cryptoKeysRepo *crypto_keys.Repo, projectsRepo *projects.Repo, vault *crypto.Vault) (mgr *keys.Manager, useTokens func(*tokens.Manager)) {
	var tokensMgrRef atomic.Pointer[tokens.Manager]
	announce := announceJWKSChange(d.Jobs)
	mgr = keys.NewManager(cryptoKeysRepo, projectsRepo, keys.Config{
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
	return mgr, tokensMgrRef.Store
}

// newModeration builds the bans and warnings.
func newModeration(cfg config.Config, d *backend.Deps, deps moderation.Deps) *moderation.Operations {
	deps.Jobs, deps.Tx, deps.AppName, deps.ContactEmail = d.Jobs, d.Tx, cfg.AppName, cfg.ContactEmail
	return moderation.New(deps)
}

// newVerification builds the verification of projects and the limit on the
// others.
func newVerification(cfg config.Config, d *backend.Deps, q *sqlc.Queries, deps verification.Deps) *verification.Operations {
	deps.Verifications, deps.Jobs, deps.Tx, deps.AppName, deps.AppURL = verification.NewRepo(q), d.Jobs, d.Tx, cfg.AppName, cfg.AppURL
	return verification.New(deps)
}

// newReports builds what the public reports, with the bot check when it's
// configured.
func newReports(cfg config.Config, d *backend.Deps, q *sqlc.Queries, authzSvc *authz.Service, auditLog *audit.Log) *reports.Operations {
	return reports.New(reports.Deps{
		Reports: reports.NewRepo(q), Authz: authzSvc, Audit: auditLog, BotCheck: botcheck.New(cfg.TurnstileSecretKey), Tx: d.Tx,
	})
}

// newLegal builds the legal documents feature and what sends its emails.
func newLegal(cfg config.Config, d *backend.Deps, deps legal_documents.Deps, templates emails.TemplateStore) (*legal_documents.Operations, *jobs.LegalMailer) {
	deps.Jobs, deps.Tx, deps.Required = d.Jobs, d.Tx, cfg.LegalAcceptanceRequired
	ops := legal_documents.New(deps)
	return ops, jobs.NewLegalMailer(jobs.LegalMailerDeps{
		Ops: ops, Queue: deps.Notices, Projects: deps.Projects, Actors: deps.Actors, Templates: templates,
		Email: d.Email, Jobs: d.Jobs, AppName: cfg.AppName, AppURL: cfg.AppURL,
	})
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

// buildChains resolves the spec's chains and adds IdentityX's own
// middlewares to them.
func buildChains(d *backend.Deps, auths httpserver.Authenticators, authzSvc *authz.Service, st *setup.State, g gates) (map[string][]func(http.Handler) http.Handler, error) {
	chains, err := d.Chains(authPrimitives(auths, authzSvc))
	if err != nil {
		return nil, err
	}
	err = wrapChains(chains, st, g, auths)
	if err != nil {
		return nil, err
	}
	return chains, nil
}

// prepare checks the wired operations, then runs what every boot writes.
func prepare(ctx context.Context, ops operations) error {
	err := requireWiring(ops)
	if err != nil {
		return err
	}
	return syncEmbeddedDefaults(ctx, ops)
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

// syncEmbeddedDefaults brings what is embedded in the binary into the
// database: the profile schemas, and the platform's legal documents that left
// draft.
func syncEmbeddedDefaults(ctx context.Context, ops operations) error {
	ctx = audit.AsSystem(ctx)
	err := ops.profiles.SyncOrganizationSchema(ctx)
	if err != nil {
		return fmt.Errorf("sync organization profile schema: %w", err)
	}
	err = ops.profiles.SyncPlatformProfileSchema(ctx)
	if err != nil {
		return fmt.Errorf("sync platform actor profile schema: %w", err)
	}
	return ops.legalDocuments.SyncPlatformDocuments(ctx)
}

// gates are what the gates ask before they refuse a caller.
type gates struct {
	hasPassword passwordChecker
	legal       legalChecker
	dataAccess  dataAccessAuthenticator
}

// wrapChains adds IdentityX's own middlewares to the spec chains, in order:
// the setup guard (before authentication), the password-setup gate and the
// legal gate (after it), and optional authentication on the public profile routes (after the
// gates, so those stay open to a caller they hold). Last, the data access
// token gets its own way in to the two routes that take it.
func wrapChains(chains map[string][]func(http.Handler) http.Handler, st *setup.State, g gates, auths httpserver.Authenticators) error {
	err := guardSetup(chains, st)
	if err != nil {
		return err
	}
	err = gatePasswordSetup(chains, g.hasPassword)
	if err != nil {
		return err
	}
	err = gateLegalAcceptance(chains, g.legal)
	if err != nil {
		return err
	}
	err = attachOptionalAuth(chains, auths)
	if err != nil {
		return err
	}
	return acceptDataAccess(chains, g.dataAccess)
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
