package app

import (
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
func serverFrom(ops operations) *server {
	return newServer(
		actors.NewHandlers(ops.actors),
		api_keys.NewHandlers(ops.apiKeys),
		audit_log.NewHandlers(ops.auditLog),
		authn.NewHandlers(ops.authn),
		email_templates.NewHandlers(ops.emailTemplates),
		invitations.NewHandlers(ops.invitations),
		legal_documents.NewHandlers(ops.legalDocuments),
		moderation.NewHandlers(ops.moderation),
		notifications.NewHandlers(ops.notifications),
		oauth_providers.NewHandlers(ops.oauthProviders),
		organizations.NewHandlers(ops.organizations),
		profile_schemas.NewHandlers(ops.profileSchemas),
		profiles.NewHandlers(ops.profiles),
		projects.NewHandlers(ops.projects),
		reports.NewHandlers(ops.reports),
		transfers.NewHandlers(ops.transfers),
		verification.NewHandlers(ops.verification),
	)
}
