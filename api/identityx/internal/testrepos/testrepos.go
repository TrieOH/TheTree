// Package testrepos is for tests only: every feature's repo over one query
// handle, for the integration tests that seed and assert through several
// features. Build wires repos one by one (ADR-0015); nothing outside tests
// imports this.
package testrepos

import (
	"context"
	"errors"
	"strings"

	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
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
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/sqlc"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

type Repos struct {
	Actors             *actors.Repo
	APIKeys            *api_keys.Repo
	AuditLog           *audit_log.Repo
	Authn              *authn.Repo
	EmailChanges       *authn.EmailChangeRepo
	ActionTokens       *action_tokens.Repo
	Blacklist          *blacklist.Repo
	CryptoKeys         *crypto_keys.Repo
	EmailTemplates     *email_templates.Repo
	Invitations        *invitations.Repo
	Moderation         *moderation.Repo
	Notifications      *notifications.Repo
	Organizations      *organizations.Repo
	OAuthProviders     *oauth_providers.Repo
	PlatformRoles      *platform_roles.Repo
	ProfileSchemas     *profile_schemas.Repo
	Profiles           *profiles.Repo
	Projects           *projects.Repo
	Transfers          *transfers.Repo
	Legal              *legal_documents.Repo
	ExternalIdentities *authn.Repo
}

func New(q *sqlc.Queries) *Repos {
	authnRepo := authn.NewRepo(q)
	return &Repos{
		Actors:             actors.NewRepo(q),
		APIKeys:            api_keys.NewRepo(q),
		AuditLog:           audit_log.NewRepo(q),
		Authn:              authnRepo,
		EmailChanges:       authn.NewEmailChangeRepo(q),
		ActionTokens:       action_tokens.NewRepo(q),
		Blacklist:          blacklist.NewRepo(q),
		CryptoKeys:         crypto_keys.NewRepo(q),
		EmailTemplates:     email_templates.NewRepo(q),
		Invitations:        invitations.NewRepo(q),
		Moderation:         moderation.NewRepo(q),
		Notifications:      notifications.NewRepo(q),
		Organizations:      organizations.NewRepo(q),
		OAuthProviders:     oauth_providers.NewRepo(q),
		PlatformRoles:      platform_roles.NewRepo(q),
		ProfileSchemas:     profile_schemas.NewRepo(q),
		Profiles:           profiles.NewRepo(q),
		Projects:           projects.NewRepo(q),
		Transfers:          transfers.NewRepo(q),
		Legal:              legal_documents.NewRepo(q),
		ExternalIdentities: authnRepo,
	}
}

// NoQueue refuses every job: in these tests an audit entry is written
// directly, or the test fails to find it.
type NoQueue struct{}

func (NoQueue) Enqueue(context.Context, libjobs.Job) error {
	return errors.New("testrepos: no job queue")
}

// Audit is an audit log over the repos' database.
func (r *Repos) Audit() *audit.Log { return audit.New(r.AuditLog, NoQueue{}) }

// LegalOps are the legal documents' operations over the repos' database, with
// nothing Required.
func (r *Repos) LegalOps(tx database.TxRunner, log *audit.Log) *legal_documents.Operations {
	return legal_documents.New(legal_documents.Deps{
		Legal: r.Legal, Drafts: r.Legal, Notices: r.Legal, Projects: r.Projects, Actors: r.Actors, PlatformRoles: r.PlatformRoles,
		Authz: authz.New(r.Organizations, r.Projects, r.PlatformRoles), Hasher: Hasher(), Audit: log, Jobs: NoQueue{}, Tx: tx,
	})
}

// TransferOps move projects and organizations, under legal's rules.
func (r *Repos) TransferOps(tx database.TxRunner, log *audit.Log, legal *legal_documents.Operations) *transfers.Operations {
	return transfers.New(transfers.Deps{
		Transfers: r.Transfers, Projects: r.Projects, Orgs: r.Organizations, Notifications: r.Notifications,
		Bans: r.Moderation, Legal: legal, Authz: authz.New(r.Organizations, r.Projects, r.PlatformRoles), Audit: log, Tx: tx,
	})
}

// Hasher hashes with the tests' fixed master key.
func Hasher() *keyedhash.Hasher {
	h, err := keyedhash.New(strings.Repeat("ab", 32))
	if err != nil {
		panic(err)
	}
	return h
}
