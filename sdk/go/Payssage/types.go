package payssage

import (
	"encoding/json"
	"time"
	"uuid"
)

type Wallet struct {
	ID             uuid.UUID  `json:"id"`
	OwnerID        uuid.UUID  `json:"owner_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	Name           string     `json:"name"`
	Sandbox        bool       `json:"sandbox"`
	FeeBps         int        `json:"fee_bps"`
	CollectorID    *uuid.UUID `json:"collector_id"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Seller struct {
	ID             uuid.UUID  `json:"id"`
	WalletID       uuid.UUID  `json:"wallet_id"`
	Provider       string     `json:"provider"`
	ProviderUserID string     `json:"provider_user_id"`
	CreatedAt      time.Time  `json:"created_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
}

type Intent struct {
	ID            uuid.UUID        `json:"id"`
	WalletID      uuid.UUID        `json:"wallet_id"`
	SellerID      uuid.UUID        `json:"seller_id"`
	CollectorID   *uuid.UUID       `json:"collector_id"`
	AmountCents   int64            `json:"amount_cents"`
	Currency      string           `json:"currency"`
	Sandbox       bool             `json:"sandbox"`
	Provider      string           `json:"provider"`
	Status        IntentStatus     `json:"status"`
	StatusDetail  *string          `json:"status_detail"`
	ProviderData  json.RawMessage  `json:"provider_data"`
	Metadata      *json.RawMessage `json:"metadata"`
	ExternalID    *string          `json:"external_id,omitempty"`
	ExternalGroup *string          `json:"external_group,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

type IntentStatus string

const (
	IntentStatusPending    IntentStatus = "pending"
	IntentStatusProcessing IntentStatus = "processing"
	IntentStatusSucceeded  IntentStatus = "succeeded"
	IntentStatusCancelled  IntentStatus = "cancelled"
	IntentStatusRejected   IntentStatus = "rejected"
	IntentStatusFailed     IntentStatus = "failed"
	IntentStatusRefunded   IntentStatus = "refunded"
)
