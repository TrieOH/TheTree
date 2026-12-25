package models

import (
	"github.com/TrieOH/ts/kit/values"

	"encoding/json"
	"time"
	"uuid"
)

type ProfileSchemaScope string

const (
	ProfileSchemaScopeActor        ProfileSchemaScope = "actor"
	ProfileSchemaScopeOrganization ProfileSchemaScope = "organization"
)

// ProjectProfileSchema holds the JSON Schema used to validate actor or
// organization profiles. When project_id is nil, the schema acts as the
// platform-wide default for its scope.
// @ A profile validation schema.
type ProjectProfileSchema struct {
	Scope ProfileSchemaScope `json:"-"`
	// @ Project the schema applies to; null = platform-wide default.
	ProjectID *uuid.UUID `json:"project_id"`
	// @ The JSON Schema (draft 2020-12) used to validate profiles.
	Schema json.RawMessage `json:"schema"`
	// @ Monotonically increasing schema version.
	Version int `json:"version"`
	// @ Whether this schema is the active one for its scope.
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// @ Request body for schema upserts.
type UpsertProfileSchemaInput struct {
	ProjectID *uuid.UUID `json:"-"`
	// @ The JSON Schema to store.
	Schema json.RawMessage `json:"schema" validate:"required" example:"{\"type\": \"object\", \"properties\": {\"full_name\": {\"type\": \"string\"}}}"`
	// @ Whether the schema should become active immediately.
	Active bool `json:"active" example:"true"`
}

// UpsertProfileInput is the input for upserting an actor's profile.
// Handle is optional; when set it must be unique across profiles.
// @ Request body for profile upserts.
type UpsertProfileInput struct {
	ActorID uuid.UUID `json:"-"`
	// @ Optional unique handle for the profile. Setting a handle that is already in
	// @ use fails; sending null or omitting the field leaves the handle unchanged.
	Handle *Handle `json:"handle"`
	// @ Profile picture URL, first-class column. Sending null or omitting the field
	// @ leaves it unchanged.
	PfpURL *values.Image `json:"pfp_url"`
	// @ Optional profile visibility (`public` or `private`). When omitted on insert,
	// @ defaults to `private` for platform actors and `public` for project actors.
	// @ When omitted on update, preserves the existing visibility.
	Visibility *ProfileVisibility `json:"visibility"`
	// @ Profile data to store, validated against the active schema.
	Profile json.RawMessage `json:"profile" validate:"required" example:"{\"full_name\": \"Jane Doe\"}"`
}
