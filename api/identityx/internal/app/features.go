package app

import (
	"fmt"
	"reflect"
	"time"

	"IdentityX/gen/db"
	queued "IdentityX/gen/jobs"
	"IdentityX/gen/server"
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
	"IdentityX/internal/rules/authz"
	memberrules "IdentityX/internal/rules/members"
	"IdentityX/internal/rules/signin"
	"IdentityX/models"
	"lib/crypto"
	"lib/oauth"

	"github.com/TrieOH/ts/kit/backend"
	"resty.dev/v3"
)

// Features are IdentityX's features, each with what it needs.
type Features struct {
	Actors         *actors.Operations
	APIKeys        *api_keys.Operations
	AuditLog       *audit_log.Operations
	Authn          *authn.Operations
	Domains        *domains.Operations
	Emails         *emails.Operations
	Invitations    *invitations.Operations
	Keys           *keys.Operations
	LegalDocuments *legal_documents.Operations
	Members        *members.Operations
	Moderation     *moderation.Operations
	Notifications  *notifications.Operations
	OAuthProviders *oauth_providers.Operations
	Organizations  *organizations.Operations
	ProfileSchemas *profile_schemas.Operations
	Profiles       *profiles.Operations
	Projects       *projects.Operations
	Reports        *reports.Operations
	Sessions       *sessions.Operations
	Transfers      *transfers.Operations
	Verification   *verification.Operations
}

// parts are what more than one feature needs.
type parts struct {
	db    *db.DB
	queue *queued.Queue
	audit *audit_log.Log
	authz *authz.Service
	// vault seals every private key and OAuth secret at rest. hasher makes the
	// hashes of emails on records that outlive an account.
	vault        *crypto.Vault
	hasher       *crypto.Hasher
	keys         *keys.Manager
	actionTokens *sessions.ActionTokenManager
}

func newParts(cfg Config, d *backend.Deps) (*parts, error) {
	queries, queue := db.NewDB(d.DB), queued.NewQueue(d.Jobs)
	vault, err := crypto.NewVault(cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	hasher, err := crypto.NewHasher(cfg.EncryptionKey, models.PersonHashLabel)
	if err != nil {
		return nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	return &parts{
		db: queries, queue: queue, audit: audit_log.NewLog(queries, d.Jobs), authz: authz.New(queries), vault: vault, hasher: hasher,
		keys: keys.NewManager(queries, keys.Config{
			KeyLifetime:    cfg.KeyLifetime,
			RefreshTTL:     cfg.RefreshTokenLifetime,
			RotateInterval: cfg.RotateKeysJobDuration,
			Vault:          vault,
		}, keys.WithOnChange(keys.Announce(queue))),
		actionTokens: sessions.NewActionTokenManager(queries, []byte(cfg.HmacSecret), sessions.ActionTokenConfig{
			VerifyTTL: cfg.EmailVerifyTokenTTL,
			ResetTTL:  cfg.EmailResetTokenTTL,
		}),
	}, nil
}

// newFeatures builds every feature. The ones that others need come first.
func newFeatures(cfg Config, d *backend.Deps, p *parts, setup *authn.State) *Features {
	f := &Features{}
	memberRules := memberrules.New(p.db, p.authz)

	f.Verification = verification.New(verification.Deps{
		DB: p.db, ActionTokens: p.actionTokens, Authz: p.authz, Audit: p.audit, Queue: p.queue, AppName: cfg.AppName, AppURL: cfg.AppURL,
	})
	f.LegalDocuments = legal_documents.New(legal_documents.Deps{
		DB: p.db, Authz: p.authz, Hasher: p.hasher, Audit: p.audit, Verification: f.Verification, Queue: p.queue,
		Email: d.Email, AppName: cfg.AppName, AppURL: cfg.AppURL, Required: cfg.LegalAcceptanceRequired, Documents: cfg.LegalDocuments,
	})
	f.Transfers = transfers.New(transfers.Deps{DB: p.db, Legal: f.LegalDocuments, Authz: p.authz, Audit: p.audit, Verification: f.Verification})
	f.Invitations = invitations.New(invitations.Deps{
		DB: p.db, Authz: p.authz, Members: memberRules, Audit: p.audit, Queue: p.queue, AppURL: cfg.AppURL, AppName: cfg.AppName,
	})

	// Signing in: who may, the tokens it gives, and the ways to do it.
	signIn := signin.New(signin.Deps{Projects: f.LegalDocuments, DB: p.db, Hasher: p.hasher, ContactEmail: cfg.ContactEmail})
	gate := sessions.NewGate(signIn, p.actionTokens)
	tokens := sessions.NewManager(p.db, sessions.Config{
		Issuer:     cfg.Issuer,
		AccessTTL:  cfg.AccessTokenLifetime,
		RefreshTTL: cfg.RefreshTokenLifetime,
		Vault:      p.vault,
	}, sessions.WithKeys(p.keys), sessions.WithLegalDeadlines(f.LegalDocuments), sessions.WithSessionGate(gate))
	f.Sessions = sessions.New(sessions.Deps{DB: p.db, Tokens: tokens, Legal: f.LegalDocuments, Audit: p.audit})
	f.APIKeys = api_keys.New(api_keys.Deps{HmacSecret: []byte(cfg.HmacSecret), DB: p.db, Authz: p.authz, Audit: p.audit})
	f.Keys = keys.New(keys.Deps{DB: p.db, Manager: p.keys})
	f.Authn = authn.New(authn.Deps{
		DB: p.db, Tokens: tokens, ActionTokens: p.actionTokens, EmailSender: emails.NewSender(p.actionTokens, cfg.AppURL, cfg.AppName, p.queue),
		Legal: f.LegalDocuments, Gate: gate, SignIn: signIn, Verification: f.Verification, Invitations: f.Invitations,
		SetupState: setup, Audit: p.audit, DisableLoginLimit: cfg.DisableRateLimit,
	})
	f.OAuthProviders = oauth_providers.New(oauth_providers.Deps{
		DB: p.db, Authz: p.authz, Tokens: tokens, Gate: gate, SignIn: signIn, Verification: f.Verification,
		Invitations: f.Invitations, Audit: p.audit, Client: resty.New().SetTimeout(15 * time.Second), Vault: p.vault,
		Meta: oauth.NewRegistry(map[string]string{"google": cfg.GoogleRedirectURI, "github": cfg.GithubRedirectURI}, cfg.OAuthAddresses),
		PlatformCreds: map[string]oauth.Credentials{
			"google": {ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret},
			"github": {ClientID: cfg.GithubClientID, ClientSecret: cfg.GithubClientSecret},
		},
	})

	f.Actors = actors.New(actors.Deps{DB: p.db, Authz: p.authz, Audit: p.audit, SignIn: signIn, Verification: f.Verification})
	f.Organizations = organizations.New(organizations.Deps{DB: p.db, Authz: p.authz, Members: memberRules, Audit: p.audit, Transfers: f.Transfers})
	f.Projects = projects.New(projects.Deps{
		Keys: p.keys, DB: p.db, Authz: p.authz, Members: memberRules, Audit: p.audit, Legal: f.LegalDocuments, Transfers: f.Transfers, Vault: p.vault,
		Verification: f.Verification,
	})
	f.Members = members.New(members.Deps{DB: p.db, Authz: p.authz, Rules: memberRules, Audit: p.audit})
	f.Domains = domains.New(domains.Deps{
		DB: p.db, Authz: p.authz, Audit: p.audit, DNS: domains.NewDoH(cfg.DomainDoHURL), Verification: f.Verification, Queue: p.queue,
	})
	f.Moderation = moderation.New(moderation.Deps{
		DB: p.db, Authz: p.authz, Hasher: p.hasher, Transfers: f.Transfers, Invitations: f.Invitations,
		Audit: p.audit, Queue: p.queue, AppName: cfg.AppName, ContactEmail: cfg.ContactEmail,
	})
	f.Reports = reports.New(reports.Deps{DB: p.db, Authz: p.authz, Audit: p.audit, BotCheck: reports.NewBotCheck(cfg.TurnstileSecretKey)})
	f.Emails = emails.New(emails.Deps{DB: p.db, Authz: p.authz, Audit: p.audit, Email: d.Email})
	f.Profiles = profiles.New(profiles.Deps{DB: p.db, Authz: p.authz})
	f.ProfileSchemas = profile_schemas.New(profile_schemas.Deps{DB: p.db, Authz: p.authz, Audit: p.audit})
	f.Notifications = notifications.New(notifications.Deps{DB: p.db})
	f.AuditLog = audit_log.New(audit_log.Deps{DB: p.db, Authz: p.authz})
	return f
}

func (f *Features) server() *server.Server {
	return server.New(
		f.Actors,
		f.APIKeys,
		f.AuditLog,
		f.Authn,
		f.Domains,
		f.Emails,
		f.Invitations,
		f.Keys,
		f.LegalDocuments,
		f.Members,
		f.Moderation,
		f.Notifications,
		f.OAuthProviders,
		f.Organizations,
		f.ProfileSchemas,
		f.Profiles,
		f.Projects,
		f.Reports,
		f.Sessions,
		f.Transfers,
		f.Verification,
	)
}

// requireWiring fails the boot when a feature lacks what does nothing while
// it's nil: the audit log, which would lose every entry of that feature
// without a sign, or the verification, which wouldn't hear of its changes.
func (f *Features) requireWiring() error {
	v := reflect.ValueOf(*f)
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
