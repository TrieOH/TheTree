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
	AuditPaymentCreated          AuditAction = "payment.created"
	AuditPaymentCancelled        AuditAction = "payment.cancelled"
	AuditPaymentRefunded         AuditAction = "payment.refunded"
	AuditWalletCreated           AuditAction = "wallet.created"
	AuditWalletSettings          AuditAction = "wallet.settings_changed"
	AuditWalletSandbox           AuditAction = "wallet.sandbox_switched"
	AuditWalletOffered           AuditAction = "wallet.offered"
	AuditWalletTransferred       AuditAction = "wallet.transferred"
	AuditWalletDeleted           AuditAction = "wallet.deleted"
	AuditWalletRestored          AuditAction = "wallet.restored"
	AuditWalletErased            AuditAction = "wallet.erased"
	AuditKeyCreated              AuditAction = "wallet_key.created"
	AuditKeyChanged              AuditAction = "wallet_key.changed"
	AuditKeyRevoked              AuditAction = "wallet_key.revoked"
	AuditCollectorCreated        AuditAction = "collector.created"
	AuditCollectorChanged        AuditAction = "collector.changed"
	AuditCollectorEnabled        AuditAction = "collector.enabled"
	AuditSellerConnecting        AuditAction = "seller.connect_started"
	AuditSellerConnected         AuditAction = "seller.connected"
	AuditSellerPaused            AuditAction = "seller.paused"
	AuditSellerDisconnected      AuditAction = "seller.disconnected"
	AuditEndpointCreated         AuditAction = "webhook_endpoint.created"
	AuditEndpointChanged         AuditAction = "webhook_endpoint.changed"
	AuditEndpointNewSecret       AuditAction = "webhook_endpoint.secret_replaced"
	AuditEndpointDeleted         AuditAction = "webhook_endpoint.deleted"
	AuditEndpointTested          AuditAction = "webhook_endpoint.tested"
	AuditDeliveryResent          AuditAction = "webhook_delivery.resent"
	AuditOrganizationCreated     AuditAction = "organization.created"
	AuditOrganizationOffered     AuditAction = "organization.offered"
	AuditOrganizationTransferred AuditAction = "organization.transferred"
	AuditOrganizationDeleted     AuditAction = "organization.deleted"
	AuditOrganizationRestored    AuditAction = "organization.restored"
	AuditOrganizationErased      AuditAction = "organization.erased"
	AuditAccountClosed           AuditAction = "account.closed"
	AuditAccountReopened         AuditAction = "account.reopened"
	AuditMemberInvited           AuditAction = "member.invited"
	AuditMemberUninvited         AuditAction = "member.uninvited"
	AuditMemberJoined            AuditAction = "member.joined"
	AuditMemberRole              AuditAction = "member.role_changed"
	AuditMemberRemoved           AuditAction = "member.removed"
)

type AuditActorKind string

const (
	AuditActorPerson   AuditActorKind = "person"
	AuditActorKey      AuditActorKind = "key"
	AuditActorPayssage AuditActorKind = "payssage"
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
	// @ The person, or the key.
	ActorID *uuid.UUID `json:"actor_id"` // the person, or the key
	// @ The key's name at the time.
	KeyName string `json:"key_name"`
	// ClaimedUser is who the app says it acted for. Nothing proves it.
	// @ Who the app said it acted for, in `X-Acting-User`. Nothing proves it.
	ClaimedUser string `json:"claimed_user"`
	// @ Where the call came from. Empty when nobody knows.
	IP string `json:"ip"`
	// @ What it was done to. The action says what kind of thing it is.
	TargetID       *uuid.UUID `json:"target_id"`
	WalletID       *uuid.UUID `json:"wallet_id"`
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
	WalletID, OrganizationID, ActorID *uuid.UUID
}

type AuditEntryList = Page[AuditEntry]
