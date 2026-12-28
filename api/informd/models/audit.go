package models

import (
	"encoding/json"
	"log/slog"
	"time"
	"uuid"
)

// AuditAction is what happened, as "<to what>.<what>".
type AuditAction string

const (
	AuditFormCreated         AuditAction = "form.created"
	AuditFormEdited          AuditAction = "form.edited"
	AuditFormOpened          AuditAction = "form.opened"
	AuditFormClosed          AuditAction = "form.closed"
	AuditFormArchived        AuditAction = "form.archived"
	AuditFormUnarchived      AuditAction = "form.unarchived"
	AuditFormRenamed         AuditAction = "form.renamed"
	AuditFormSettings        AuditAction = "form.settings_changed"
	AuditFormBlocked         AuditAction = "form.blocked"
	AuditFormUnblocked       AuditAction = "form.unblocked"
	AuditFormLinksCreated    AuditAction = "form_links.created"
	AuditFormLinkDeleted     AuditAction = "form_link.deleted"
	AuditResponseTagged      AuditAction = "response.tagged"
	AuditResponseCorrected   AuditAction = "response.corrected"
	AuditResponseDeleted     AuditAction = "response.deleted"
	AuditResponsesExported   AuditAction = "responses.exported"
	AuditKeyCreated          AuditAction = "key.created"
	AuditKeyChanged          AuditAction = "key.changed"
	AuditKeyRevoked          AuditAction = "key.revoked"
	AuditTransferOffered     AuditAction = "transfer.offered"
	AuditTransferAccepted    AuditAction = "transfer.accepted"
	AuditAccountClosed       AuditAction = "account.closed"
	AuditAccountReopened     AuditAction = "account.reopened"
	AuditPersonErased        AuditAction = "person.erased"
	AuditDeleted             AuditAction = "deleted"
	AuditRestored            AuditAction = "restored"
	AuditWebhookCreated      AuditAction = "webhook.created"
	AuditWebhookChanged      AuditAction = "webhook.changed"
	AuditWebhookDeleted      AuditAction = "webhook.deleted"
	AuditFormPublished       AuditAction = "form.published"
	AuditNamespaceCreated    AuditAction = "namespace.created"
	AuditNamespaceChanged    AuditAction = "namespace.changed"
	AuditGroupCreated        AuditAction = "group.created"
	AuditGroupChanged        AuditAction = "group.changed"
	AuditOrganizationCreated AuditAction = "organization.created"
	AuditOrganizationRenamed AuditAction = "organization.renamed"
	AuditGroupMoved          AuditAction = "group.moved"
	AuditFormMoved           AuditAction = "form.moved"
	AuditMemberInvited       AuditAction = "member.invited"
	AuditMemberUninvited     AuditAction = "member.uninvited"
	AuditMemberJoined        AuditAction = "member.joined"
	AuditMemberRole          AuditAction = "member.role_changed"
	AuditMemberRemoved       AuditAction = "member.removed"
)

type AuditActorKind string

const (
	AuditActorPerson  AuditActorKind = "person"
	AuditActorKey     AuditActorKind = "key"
	AuditActorInformd AuditActorKind = "informd"
)

// AuditEntry says who did what, to what, when, from where, and if it worked.
type AuditEntry struct {
	ID         uuid.UUID   `json:"id"`
	OccurredAt time.Time   `json:"occurred_at"`
	Action     AuditAction `json:"action"`
	// @ Important entries are kept for 5 years, the others for 6 months.
	Important bool           `json:"important"`
	Failed    bool           `json:"failed"`
	ActorKind AuditActorKind `json:"actor_kind"`
	// @ The person or the app key that did it. Null when Informd did it itself.
	ActorID *uuid.UUID `json:"actor_id"`
	// @ The key's name at the time.
	KeyName string `json:"key_name"`
	// @ Who the app said it acted for, in `X-Acting-User`. Nothing proves it.
	ClaimedUser string `json:"claimed_user"`
	// @ Where the call came from. Empty when nobody knows.
	IP string `json:"ip"`
	// @ What it was done to. The action says what kind of thing it is.
	TargetID       *uuid.UUID `json:"target_id"`
	FormID         *uuid.UUID `json:"form_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	// @ What changed, as it was.
	Before *json.RawMessage `json:"before"`
	// @ What changed, as it is now. A value that is never saved shows as `[redacted]`.
	After *json.RawMessage `json:"after"`
}

// LogValue is what the logs may show of an entry that was lost.
func (e AuditEntry) LogValue() slog.Value {
	return slog.GroupValue(slog.String("action", string(e.Action)), slog.String("entry_id", e.ID.String()))
}

type AuditFilter struct {
	Action   *string
	TargetID *uuid.UUID
	Since    *time.Time
	Until    *time.Time
	Cursor   *uuid.UUID
	Limit    *int
}

// AuditScope is whose entries to list: only one of them is set.
type AuditScope struct {
	FormID, GroupID, NamespaceID, OrganizationID, ActorID *uuid.UUID
}

type AuditEntryList = Page[AuditEntry]
