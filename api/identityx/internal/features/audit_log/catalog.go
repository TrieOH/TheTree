package audit_log

import (
	"maps"
	"slices"

	"IdentityX/models"
)

// rule is how an action is kept.
type rule struct {
	target models.AuditTargetType
	// important entries are kept for ImportantYears and are what the
	// platform view shows by default; the rest are routine.
	important bool
	// fields are the Before and After keys whose values may be stored. Any
	// other key is stored as Redacted, so a new field is safe until somebody
	// lists it here. Never list an email, a CPF or CNPJ, a legal name, a
	// token or a secret.
	fields []string
	// byPlatform is what IdentityX's admins do to a project. The project sees
	// it happened, but not which person did it, nor from where (HideAdmins).
	byPlatform bool
}

func allow(fields ...string) []string { return fields }

// catalog has one rule per action the spec declares. Adding an event is a
// value in the spec's AuditAction, its constant in models, and a line here.
var catalog = map[models.AuditAction]rule{
	models.AuditUserSignedUp:             {target: models.AuditTargetUser, fields: allow("method")},
	models.AuditUserCreated:              {target: models.AuditTargetUser, fields: allow("type", "method")},
	models.AuditUserEmailVerified:        {target: models.AuditTargetUser},
	models.AuditUserLogin:                {target: models.AuditTargetUser, fields: allow("method", "reason")},
	models.AuditUserTokenRefreshed:       {target: models.AuditTargetUser},
	models.AuditUserLogout:               {target: models.AuditTargetUser},
	models.AuditUserLogoutAll:            {target: models.AuditTargetUser},
	models.AuditUserPasswordSet:          {target: models.AuditTargetUser},
	models.AuditUserPasswordChanged:      {target: models.AuditTargetUser, fields: allow("revoked_api_keys")},
	models.AuditUserPasswordReset:        {target: models.AuditTargetUser, fields: allow("revoked_api_keys")},
	models.AuditUserEmailChangeRequested: {target: models.AuditTargetUser},
	models.AuditUserEmailChanged:         {target: models.AuditTargetUser},
	models.AuditUserIdentityLinked:       {target: models.AuditTargetUser, fields: allow("provider")},
	models.AuditUserIdentityUnlinked:     {target: models.AuditTargetUser, fields: allow("provider")},
	models.AuditUserDeactivated:          {target: models.AuditTargetUser, fields: allow("paused_projects")},
	models.AuditUserReactivated:          {target: models.AuditTargetUser},
	models.AuditUserDeleted:              {target: models.AuditTargetUser},
	// Never the reason: it's free text about a person, and bans keep it.
	models.AuditUserBanned:   {target: models.AuditTargetUser, important: true, fields: allow("ban_id")},
	models.AuditUserUnbanned: {target: models.AuditTargetUser, important: true, fields: allow("ban_id")},

	models.AuditOrganizationCreated:           {target: models.AuditTargetOrganization, important: true, fields: allow("name", "slug", "visibility", "pfp_url", "owner_id")},
	models.AuditOrganizationUpdated:           {target: models.AuditTargetOrganization, fields: allow("name", "slug", "visibility", "pfp_url", "owner_id")},
	models.AuditOrganizationTransferred:       {target: models.AuditTargetOrganization, important: true, fields: allow("owner_id", "agreement_version")},
	models.AuditOrganizationTransferOffered:   {target: models.AuditTargetOrganization, important: true, fields: allow("owner_id")},
	models.AuditOrganizationTransferDeclined:  {target: models.AuditTargetOrganization, important: true, fields: allow("owner_id")},
	models.AuditOrganizationTransferCancelled: {target: models.AuditTargetOrganization, important: true, fields: allow("owner_id")},
	models.AuditOrganizationDeleted:           {target: models.AuditTargetOrganization, important: true, fields: allow("name", "slug", "visibility", "pfp_url", "owner_id")},
	models.AuditOrganizationErased:            {target: models.AuditTargetOrganization, important: true, fields: allow("name")},
	models.AuditOrganizationMemberRoleChanged: {target: models.AuditTargetUser, important: true, fields: allow("role")},
	models.AuditOrganizationMemberRemoved:     {target: models.AuditTargetUser, important: true, fields: allow("role", "revoked_api_keys")},
	models.AuditOrganizationMemberLeft:        {target: models.AuditTargetUser, important: true, fields: allow("role")},

	models.AuditProjectCreated:           {target: models.AuditTargetProject, important: true, fields: allow("name", "brand_slug", "domain", "owner_id", "agreement_version")},
	models.AuditProjectUpdated:           {target: models.AuditTargetProject, fields: allow("name", "logo_url", "description", "show_on_profile")},
	models.AuditProjectTransferred:       {target: models.AuditTargetProject, important: true, fields: allow("owner_id", "organization_id", "agreement_version")},
	models.AuditProjectTransferOffered:   {target: models.AuditTargetProject, important: true, fields: allow("owner_id", "organization_id")},
	models.AuditProjectTransferDeclined:  {target: models.AuditTargetProject, important: true, fields: allow("owner_id", "organization_id")},
	models.AuditProjectTransferCancelled: {target: models.AuditTargetProject, important: true, fields: allow("owner_id", "organization_id")},
	// Only that it changed, and which kind of tax id it is.
	models.AuditProjectLegalIdentitySet: {target: models.AuditTargetProject, important: true, fields: allow("type")},
	models.AuditProjectDeleted:          {target: models.AuditTargetProject, important: true, fields: allow("name", "brand_slug", "owner_id")},
	// Its data went for good, 30 days after it was deleted.
	models.AuditProjectErased:            {target: models.AuditTargetProject, important: true, fields: allow("name", "brand_slug")},
	models.AuditProjectMemberRoleChanged: {target: models.AuditTargetUser, important: true, fields: allow("role")},
	models.AuditProjectMemberRemoved:     {target: models.AuditTargetUser, important: true, fields: allow("role", "revoked_api_keys")},
	models.AuditProjectMemberLeft:        {target: models.AuditTargetUser, important: true, fields: allow("role")},
	models.AuditProjectDomainSet:         {target: models.AuditTargetProject, important: true, fields: allow("domain", "verified")},
	models.AuditProjectDomainRemoved:     {target: models.AuditTargetProject, important: true, fields: allow("domain", "verified")},
	models.AuditProjectDomainVerified:    {target: models.AuditTargetProject, important: true, fields: allow("domain")},
	models.AuditProjectDomainUnverified:  {target: models.AuditTargetProject, important: true, fields: allow("domain")},
	models.AuditProjectBanned:            {target: models.AuditTargetProject, important: true, byPlatform: true, fields: allow("ban_id")},
	models.AuditProjectUnbanned:          {target: models.AuditTargetProject, important: true, byPlatform: true, fields: allow("ban_id")},
	models.AuditProjectWarned:            {target: models.AuditTargetProject, important: true, byPlatform: true, fields: allow("warning_id", "deadline")},

	models.AuditProjectVerified:         {target: models.AuditTargetProject, important: true},
	models.AuditProjectVerificationLost: {target: models.AuditTargetProject, important: true, fields: allow("missing", "grace_ends_at")},
	// Never the address, nor the contact's name.
	models.AuditProjectSupportEmailConfirmed:        {target: models.AuditTargetProject, important: true},
	models.AuditProjectDataProtectionContactSet:     {target: models.AuditTargetProject, important: true},
	models.AuditProjectDataProtectionContactRemoved: {target: models.AuditTargetProject, important: true},

	// A project must never learn of a report, so these carry neither its id
	// nor its organization's. Nor do they have anything the reporter typed.
	models.AuditReportReceived: {target: models.AuditTargetReport, important: true, fields: allow("reason")},
	models.AuditReportHandled:  {target: models.AuditTargetReport, important: true, fields: allow("status")},

	models.AuditInvitationCreated: {target: models.AuditTargetInvitation, fields: allow("role")},
	models.AuditInvitationResent:  {target: models.AuditTargetInvitation, fields: allow("role")},
	models.AuditInvitationRevoked: {target: models.AuditTargetInvitation, fields: allow("role")},
	// Accepting is the only way to get a role, so it's a role change.
	models.AuditInvitationAccepted: {target: models.AuditTargetInvitation, important: true, fields: allow("role")},
	models.AuditInvitationDeclined: {target: models.AuditTargetInvitation, fields: allow("role")},

	models.AuditAPIKeyCreated: {target: models.AuditTargetAPIKey, important: true, fields: allow("name", "subject_id", "expires_at")},
	models.AuditAPIKeyRevoked: {target: models.AuditTargetAPIKey, important: true, fields: allow("name", "subject_id", "revoked_api_keys")},

	models.AuditOAuthProviderCreated:  {target: models.AuditTargetOAuthProvider, fields: allow("provider", "client_id", "callback_url")},
	models.AuditOAuthProviderUpdated:  {target: models.AuditTargetOAuthProvider, fields: allow("client_id", "callback_url")},
	models.AuditOAuthProviderEnabled:  {target: models.AuditTargetOAuthProvider, fields: allow("provider")},
	models.AuditOAuthProviderDisabled: {target: models.AuditTargetOAuthProvider, fields: allow("provider")},
	models.AuditOAuthProviderDeleted:  {target: models.AuditTargetOAuthProvider, fields: allow("provider", "client_id", "callback_url")},

	models.AuditEmailTemplateUpdated: {target: models.AuditTargetEmailTemplate, fields: allow("kind")},
	models.AuditEmailTemplateReset:   {target: models.AuditTargetEmailTemplate, fields: allow("kind")},

	models.AuditProfileSchemaUpdated: {target: models.AuditTargetProfileSchema, fields: allow("scope", "version", "active")},

	models.AuditPlatformRoleGranted: {target: models.AuditTargetUser, important: true, fields: allow("role")},

	models.AuditLegalDocumentPublished: {target: models.AuditTargetLegalDocument, important: true, fields: allow("kind", "version", "change", "effective_at", "scheduled_by")},
	models.AuditLegalDocumentWithdrawn: {target: models.AuditTargetLegalDocument, important: true, fields: allow("kind", "version", "change", "effective_at")},
	// Routine: legal_acceptances is the record that proves it.
	models.AuditLegalDocumentAccepted: {target: models.AuditTargetLegalDocument, fields: allow("kind", "version", "language")},

	models.AuditLegalAcceptancesExported: {target: models.AuditTargetLegalDocument, fields: allow("kind", "rows")},

	models.AuditLegalDraftSaved: {target: models.AuditTargetLegalDocument, fields: allow("kind", "change", "publish_on")},
	// Scheduling is the decision to publish; the job only carries it out.
	models.AuditLegalDraftScheduled:   {target: models.AuditTargetLegalDocument, important: true, fields: allow("kind", "change", "publish_on")},
	models.AuditLegalDraftUnscheduled: {target: models.AuditTargetLegalDocument, important: true, fields: allow("kind", "change", "publish_on")},
	models.AuditLegalDraftDeleted:     {target: models.AuditTargetLegalDocument, fields: allow("kind")},
}

// Known reports whether action is one the log records.
func Known(action models.AuditAction) bool {
	_, ok := catalog[action]
	return ok
}

// HideAdmins is entries as a project or an organization may see them: what an
// admin of IdentityX did there shows as the system's. byActor is whether the
// caller asked for one actor's entries, who then can't be told by asking.
func HideAdmins(entries []models.AuditEntry, byActor bool) []models.AuditEntry {
	out := make([]models.AuditEntry, 0, len(entries))
	for _, e := range entries {
		if catalog[e.Action].byPlatform {
			if byActor {
				continue
			}
			e.ActorKind, e.ActorID, e.APIKeyID, e.IP, e.UserAgent = models.AuditActorSystem, nil, nil, nil, nil
		}
		out = append(out, e)
	}
	return out
}

// Actions lists every action the log records, sorted.
func Actions() []models.AuditAction {
	return slices.Sorted(maps.Keys(catalog))
}
