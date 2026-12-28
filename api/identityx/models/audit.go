package models

import (
	"encoding/json"
	"log/slog"
	"time"
	"uuid"
)

// AuditAction is what an audit entry records. The spec declares the values
// (AuditAction in features/audit_log/spec.yml) and features/audit_log says how
// each is kept; a test holds the three together.
// @ What was done. New values are added over time, so handle an unknown
// @ one.
type AuditAction string

const (
	AuditUserSignedUp             AuditAction = "user.signed_up"
	AuditUserCreated              AuditAction = "user.created"
	AuditUserEmailVerified        AuditAction = "user.email_verified"
	AuditUserLogin                AuditAction = "user.login"
	AuditUserTokenRefreshed       AuditAction = "user.token_refreshed" //nolint:gosec // an event name, not a credential
	AuditUserLogout               AuditAction = "user.logout"
	AuditUserLogoutAll            AuditAction = "user.logout_all"
	AuditUserPasswordSet          AuditAction = "user.password_set"
	AuditUserPasswordChanged      AuditAction = "user.password_changed"
	AuditUserPasswordReset        AuditAction = "user.password_reset"
	AuditUserEmailChangeRequested AuditAction = "user.email_change_requested"
	AuditUserEmailChanged         AuditAction = "user.email_changed"
	AuditUserIdentityLinked       AuditAction = "user.identity_linked"
	AuditUserIdentityUnlinked     AuditAction = "user.identity_unlinked"
	AuditUserDeactivated          AuditAction = "user.deactivated"
	AuditUserReactivated          AuditAction = "user.reactivated"
	AuditUserDeleted              AuditAction = "user.deleted"
	AuditUserBanned               AuditAction = "user.banned"
	AuditUserUnbanned             AuditAction = "user.unbanned"

	AuditOrganizationCreated           AuditAction = "organization.created"
	AuditOrganizationUpdated           AuditAction = "organization.updated"
	AuditOrganizationTransferred       AuditAction = "organization.transferred"
	AuditOrganizationTransferOffered   AuditAction = "organization.transfer_offered"
	AuditOrganizationTransferDeclined  AuditAction = "organization.transfer_declined"
	AuditOrganizationTransferCancelled AuditAction = "organization.transfer_cancelled"
	AuditOrganizationDeleted           AuditAction = "organization.deleted"
	AuditOrganizationErased            AuditAction = "organization.erased"
	AuditOrganizationMemberRoleChanged AuditAction = "organization.member_role_changed"
	AuditOrganizationMemberRemoved     AuditAction = "organization.member_removed"
	AuditOrganizationMemberLeft        AuditAction = "organization.member_left"

	AuditProjectCreated           AuditAction = "project.created"
	AuditProjectUpdated           AuditAction = "project.updated"
	AuditProjectTransferred       AuditAction = "project.transferred"
	AuditProjectTransferOffered   AuditAction = "project.transfer_offered"
	AuditProjectTransferDeclined  AuditAction = "project.transfer_declined"
	AuditProjectTransferCancelled AuditAction = "project.transfer_cancelled"
	AuditProjectLegalIdentitySet  AuditAction = "project.legal_identity_set"
	AuditProjectDeleted           AuditAction = "project.deleted"
	AuditProjectErased            AuditAction = "project.erased"
	AuditProjectMemberRoleChanged AuditAction = "project.member_role_changed"
	AuditProjectMemberRemoved     AuditAction = "project.member_removed"
	AuditProjectMemberLeft        AuditAction = "project.member_left"
	AuditProjectDomainSet         AuditAction = "project.domain_set"
	AuditProjectDomainRemoved     AuditAction = "project.domain_removed"
	AuditProjectDomainVerified    AuditAction = "project.domain_verified"
	AuditProjectDomainUnverified  AuditAction = "project.domain_unverified"
	AuditProjectBanned            AuditAction = "project.banned"
	AuditProjectUnbanned          AuditAction = "project.unbanned"
	AuditProjectWarned            AuditAction = "project.warned"

	AuditProjectVerified                     AuditAction = "project.verified"
	AuditProjectVerificationLost             AuditAction = "project.verification_lost"
	AuditProjectSupportEmailConfirmed        AuditAction = "project.support_email_confirmed"
	AuditProjectDataProtectionContactSet     AuditAction = "project.data_protection_contact_set"
	AuditProjectDataProtectionContactRemoved AuditAction = "project.data_protection_contact_removed"

	AuditReportReceived AuditAction = "report.received"
	AuditReportHandled  AuditAction = "report.handled"

	AuditInvitationCreated  AuditAction = "invitation.created"
	AuditInvitationResent   AuditAction = "invitation.resent"
	AuditInvitationRevoked  AuditAction = "invitation.revoked"
	AuditInvitationAccepted AuditAction = "invitation.accepted"
	AuditInvitationDeclined AuditAction = "invitation.declined"

	AuditAPIKeyCreated AuditAction = "api_key.created"
	AuditAPIKeyRevoked AuditAction = "api_key.revoked"

	AuditOAuthProviderCreated  AuditAction = "oauth_provider.created"
	AuditOAuthProviderUpdated  AuditAction = "oauth_provider.updated"
	AuditOAuthProviderEnabled  AuditAction = "oauth_provider.enabled"
	AuditOAuthProviderDisabled AuditAction = "oauth_provider.disabled"
	AuditOAuthProviderDeleted  AuditAction = "oauth_provider.deleted"

	AuditEmailTemplateUpdated AuditAction = "email_template.updated"
	AuditEmailTemplateReset   AuditAction = "email_template.reset"

	AuditProfileSchemaUpdated AuditAction = "profile_schema.updated"

	AuditPlatformRoleGranted AuditAction = "platform_role.granted"

	AuditLegalDocumentPublished AuditAction = "legal_document.published"
	AuditLegalDocumentAccepted  AuditAction = "legal_document.accepted"
	AuditLegalDocumentWithdrawn AuditAction = "legal_document.withdrawn"

	AuditLegalAcceptancesExported AuditAction = "legal_document.acceptances_exported"

	AuditLegalDraftSaved       AuditAction = "legal_draft.saved"
	AuditLegalDraftScheduled   AuditAction = "legal_draft.scheduled"
	AuditLegalDraftUnscheduled AuditAction = "legal_draft.unscheduled"
	AuditLegalDraftDeleted     AuditAction = "legal_draft.deleted"
)

type AuditActorKind string

const (
	// AuditActorHuman with no actor id is a person nobody could identify,
	// like whoever is behind a failed login.
	AuditActorHuman   AuditActorKind = "human"
	AuditActorService AuditActorKind = "service"
	AuditActorAPIKey  AuditActorKind = "api_key"
	AuditActorSystem  AuditActorKind = "system"
)

type AuditTargetType string

const (
	AuditTargetUser          AuditTargetType = "user"
	AuditTargetOrganization  AuditTargetType = "organization"
	AuditTargetProject       AuditTargetType = "project"
	AuditTargetInvitation    AuditTargetType = "invitation"
	AuditTargetAPIKey        AuditTargetType = "api_key"
	AuditTargetOAuthProvider AuditTargetType = "oauth_provider"
	AuditTargetEmailTemplate AuditTargetType = "email_template"
	AuditTargetProfileSchema AuditTargetType = "profile_schema"
	AuditTargetLegalDocument AuditTargetType = "legal_document"
	AuditTargetReport        AuditTargetType = "report"
)

type AuditOutcome string

const (
	AuditSuccess AuditOutcome = "success"
	AuditFailure AuditOutcome = "failure"
)

// AuditEntry is one row of the audit log. Before and After hold only what
// the action allows (features/audit_log), and are nil when there is nothing to
// compare.
// @ One audit log entry. It never changes, and it stays after what it
// @ names is deleted.
type AuditEntry struct {
	ID         uuid.UUID   `json:"id"`
	OccurredAt time.Time   `json:"occurred_at"`
	Action     AuditAction `json:"action"`
	// @ Important entries are kept for 5 years, the others for 6 months.
	Important bool           `json:"important"`
	Outcome   AuditOutcome   `json:"outcome"`
	ActorKind AuditActorKind `json:"actor_kind"`
	// @ Who did it. Null for the system, and for a person nobody could identify (a
	// @ failed login).
	ActorID *uuid.UUID `json:"actor_id"`
	// @ The API key it was done with, when `actor_kind` is `api_key`.
	APIKeyID       *uuid.UUID      `json:"api_key_id"`
	TargetType     AuditTargetType `json:"target_type"`
	TargetID       *uuid.UUID      `json:"target_id"`
	ProjectID      *uuid.UUID      `json:"project_id"`
	OrganizationID *uuid.UUID      `json:"organization_id"`
	// @ The client's address, when it's known.
	IP *string `json:"ip"`
	// @ What the client said it was.
	UserAgent *string `json:"user_agent"`
	// @ Values before a change, only the ones that changed. A value that isn't stored
	// @ reads `[redacted]`.
	Before *json.RawMessage `json:"before"`
	// @ Values after a change, or the details of an event. A value that isn't stored
	// @ reads `[redacted]`.
	After *json.RawMessage `json:"after"`
}

// LogValue is what the logs may show of an entry that was lost. Neither the IP
// nor the user agent: logs leave this service.
func (e AuditEntry) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("action", string(e.Action)),
		slog.String("entry_id", e.ID.String()),
		slog.Time("occurred_at", e.OccurredAt),
		slog.Any("actor_id", e.ActorID),
		slog.Any("target_id", e.TargetID),
	)
}

// AuditEntryList is one page, newest first. NextCursor is nil on the last.
// @ One page of the audit log.
type AuditEntryList struct {
	Items []AuditEntry `json:"items"`
	// @ Pass it as `cursor` to get the next page; null on the last one.
	NextCursor *uuid.UUID `json:"next_cursor"`
}

// AuditFilter is what every view filters and pages by.
type AuditFilter struct {
	Action   *AuditAction
	ActorID  *uuid.UUID
	TargetID *uuid.UUID
	// Since is inclusive, Until exclusive.
	Since *time.Time
	Until *time.Time
	// Cursor is the last entry of the previous page.
	Cursor *uuid.UUID
	Limit  *int
}

// ListPlatformAuditLogInput is an AuditFilter plus what only the platform
// view offers. The fields are spelled out because gluegen doesn't fill an
// embedded struct.
type ListPlatformAuditLogInput struct {
	Action         *AuditAction
	ActorID        *uuid.UUID
	TargetID       *uuid.UUID
	Since          *time.Time
	Until          *time.Time
	Cursor         *uuid.UUID
	Limit          *int
	IncludeRoutine *bool
	OrganizationID *uuid.UUID
	ProjectID      *uuid.UUID
	UserID         *uuid.UUID
}
