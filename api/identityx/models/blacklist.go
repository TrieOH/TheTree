package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type BlacklistEntryType string

const (
	BlacklistEntryTypeActor  BlacklistEntryType = "actor"
	BlacklistEntryTypeToken  BlacklistEntryType = "token"
	BlacklistEntryTypeAPIKey BlacklistEntryType = "api_key"
	BlacklistEntryTypeEmail  BlacklistEntryType = "email"
	BlacklistEntryTypeIP     BlacklistEntryType = "ip"
	// BlacklistEntryTypeProject is never stored: it's how a ban that closes
	// an actor's project reads when a token is verified.
	BlacklistEntryTypeProject BlacklistEntryType = "project"
)

type BlacklistEntry struct {
	ID               uuid.UUID          `json:"id"`
	CreatedByActorID *uuid.UUID         `json:"created_by_actor_id"`
	ProjectID        *uuid.UUID         `json:"project_id"`
	Type             BlacklistEntryType `json:"type"`
	Target           string             `json:"target"`
	Reason           *string            `json:"reason"`
	Metadata         *json.RawMessage   `json:"metadata"`
	CreatedAt        time.Time          `json:"created_at"`
	ExpiresAt        *time.Time         `json:"expires_at"`
}
