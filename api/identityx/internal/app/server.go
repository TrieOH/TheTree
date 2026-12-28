package app

import (
	"IdentityX/gen/server"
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
)

// operations is every feature's operations. Build fills all of it; the
// app tests fill only what their routes reach.
type operations struct {
	actors         *actors.Operations
	apiKeys        *api_keys.Operations
	auditLog       *audit_log.Operations
	authn          *authn.Operations
	emailTemplates *email_templates.Operations
	invitations    *invitations.Operations
	legalDocuments *legal_documents.Operations
	moderation     *moderation.Operations
	notifications  *notifications.Operations
	oauthProviders *oauth_providers.Operations
	organizations  *organizations.Operations
	profileSchemas *profile_schemas.Operations
	profiles       *profiles.Operations
	projects       *projects.Operations
	reports        *reports.Operations
	transfers      *transfers.Operations
	verification   *verification.Operations
}

// serverFrom builds the server from ops; a nil field gives handlers that
// the app tests never reach.
func serverFrom(ops operations) *server.Server {
	return server.New(
		ops.actors,
		ops.apiKeys,
		ops.auditLog,
		ops.authn,
		ops.emailTemplates,
		ops.invitations,
		ops.legalDocuments,
		ops.moderation,
		ops.notifications,
		ops.oauthProviders,
		ops.organizations,
		ops.profileSchemas,
		ops.profiles,
		ops.projects,
		ops.reports,
		ops.transfers,
		ops.verification,
	)
}
