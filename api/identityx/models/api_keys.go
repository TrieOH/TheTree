package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// @ A static API key record.
type APIKey struct {
	ID uuid.UUID `json:"id"`
	// @ Actor the key is bound to: a service, a machine or a user of the
	// @ project.
	SubjectID uuid.UUID `json:"subject_id"`
	// @ Project the key belongs to.
	ProjectID *uuid.UUID `json:"project_id,omitempty"`
	Name      string     `json:"name"`
	// @ Short prefix for identifying the key (e.g. `idx_abc123`).
	DisplayPrefix string          `json:"display_prefix"`
	KeyHash       []byte          `json:"-"`
	Metadata      json.RawMessage `json:"metadata"`
	ExpiresAt     *time.Time      `json:"expires_at"`
	RevokedAt     *time.Time      `json:"revoked_at"`
	LastUsedAt    *time.Time      `json:"last_used_at"`
	CreatedBy     *uuid.UUID      `json:"created_by"`
	// @ The key a service or machine made this one with. Null when a person
	// @ made it.
	CreatedWith *uuid.UUID `json:"created_with"`
	CreatedAt   time.Time  `json:"created_at"`
}

// @ Result of API key creation.
type CreateAPIKeyResponse struct {
	Key *APIKey `json:"key"`
	// @ The full key, returned exactly once. Store it securely; it
	// @ cannot be retrieved again.
	RawKey string `json:"raw_key"`
}

// NotificationAPIKeysLeft tells a project's owner that a member who left, or
// was banned, made keys that still work.
const NotificationAPIKeysLeft = "api_keys_left"
