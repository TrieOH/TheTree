package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// ProfileSchemaScope identifies whether a profile schema applies to actor
// profiles or organization profiles.
type ProfileSchemaScope string

const (
	ProfileSchemaScopeActor        ProfileSchemaScope = "actor"
	ProfileSchemaScopeOrganization ProfileSchemaScope = "organization"
)

// ProjectProfileSchema holds the JSON Schema used to validate actor or
// organization profiles. When project_id is nil, the schema acts as the
// platform-wide default for its scope.
type ProjectProfileSchema struct {
	Scope     ProfileSchemaScope `json:"-"`
	ProjectID *uuid.UUID         `json:"project_id"`
	Schema    json.RawMessage    `json:"schema"`
	Version   int                `json:"version"`
	Active    bool               `json:"active"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

// UpsertProfileSchemaRequest is the HTTP request body for setting a profile schema.

type UpsertProfileSchemaInput struct {
	ProjectID *uuid.UUID
	Schema    json.RawMessage
	Active    bool
}

// UpsertProfileRequest is the HTTP request body for upserting an actor's profile.
// Handle is optional; when set it must be unique among profiles.

type UpsertProfileInput struct {
	ActorID    uuid.UUID
	Handle     *string
	PfpURL     *string
	Visibility *ProfileVisibility
	Profile    json.RawMessage
}
