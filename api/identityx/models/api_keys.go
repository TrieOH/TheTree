package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type APIKey struct {
	ID            uuid.UUID       `json:"id"`
	SubjectID     uuid.UUID       `json:"subject_id"`
	ProjectID     *uuid.UUID      `json:"project_id,omitempty"`
	Name          string          `json:"name"`
	DisplayPrefix string          `json:"display_prefix"`
	KeyHash       []byte          `json:"-"`
	Metadata      json.RawMessage `json:"metadata"`
	ExpiresAt     *time.Time      `json:"expires_at"`
	RevokedAt     *time.Time      `json:"revoked_at"`
	LastUsedAt    *time.Time      `json:"last_used_at"`
	CreatedBy     uuid.UUID       `json:"created_by"`
	CreatedAt     time.Time       `json:"created_at"`
}

// PlatformKeyScope is the scope of a platform key, where a project's key has
// its project's ID.
const PlatformKeyScope = "platform"

type CreateAPIKeyInput struct {
	SubjectID *uuid.UUID `json:"subject_id"`
	Name      string     `json:"name"`
	Env       string     `json:"env"`
	ExpiresAt *time.Time `json:"expires_at"`
	ProjectID *uuid.UUID
}

type CreateAPIKeyResponse struct {
	Key    *APIKey `json:"key"`
	RawKey string  `json:"raw_key"`
}
