package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type AuthMethod string

const (
	PasswordAuthMethod AuthMethod = "password"
	APIKeyAuthMethod   AuthMethod = "api_key"
	GoogleAuthMethod   AuthMethod = "google_auth"
	GithubAuthMethod   AuthMethod = "github_auth"
)

type ActorType string

const (
	HumanActorType   ActorType = "human"
	ServiceActorType ActorType = "service"
	MachineActorType ActorType = "machine"
)

type Actor struct {
	ID           uuid.UUID        `json:"id"`
	ProjectID    *uuid.UUID       `json:"project_id"`
	AuthMethod   AuthMethod       `json:"auth_method"`
	VerifiedAt   *time.Time       `json:"verified_at"`
	PasswordHash *string          `json:"-"`
	Email        *string          `json:"email"`
	Type         ActorType        `json:"type"`
	Metadata     *json.RawMessage `json:"metadata"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
	DeletedAt    *time.Time       `json:"deleted_at"`
}

// ProfileVisibility controls whether a profile is publicly readable or
// restricted to authorized callers.
type ProfileVisibility string

const (
	ProfileVisibilityPublic  ProfileVisibility = "public"
	ProfileVisibilityPrivate ProfileVisibility = "private"
)

// ProfileKind distinguishes actor profiles from organization profiles in
// unified handle resolution responses.
type ProfileKind string

const (
	ProfileKindActor        ProfileKind = "actor"
	ProfileKindOrganization ProfileKind = "organization"
)

// ProfileCaller identifies the authenticated caller for profile visibility
// checks. A zero-value ProfileCaller (ID == nil) represents an anonymous caller.
type ProfileCaller struct {
	ID        *uuid.UUID
	ProjectID *uuid.UUID
	Type      *ActorType
}

// HandleProfile is the unified response returned by GET /profiles/by-handle/{handle}.
type HandleProfile struct {
	Kind           ProfileKind       `json:"kind"`
	ActorID        *uuid.UUID        `json:"actor_id,omitempty"`
	ActorProjectID *uuid.UUID        `json:"-"`
	OrganizationID *uuid.UUID        `json:"organization_id,omitempty"`
	Name           *string           `json:"name,omitempty"`
	Handle         *string           `json:"handle"`
	PfpURL         *string           `json:"pfp_url"`
	Visibility     ProfileVisibility `json:"visibility"`
	Profile        json.RawMessage   `json:"profile"`
	SchemaVersion  int               `json:"schema_version"`
	Outdated       bool              `json:"outdated"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// HandleAvailability is the response returned by GET /profiles/handles/{handle}:available.
type HandleAvailability struct {
	Available bool `json:"available"`
}

// ActorProfile is a single profile document per actor. SchemaVersion points
// at the profile schema version the document was validated against;
// Outdated flags documents that no longer validate against the active
// schema and were not migrated (admin resolves them manually).
type ActorProfile struct {
	ActorID       uuid.UUID         `json:"actor_id"`
	Handle        *string           `json:"handle"`
	PfpURL        *string           `json:"pfp_url"`
	Visibility    ProfileVisibility `json:"visibility"`
	Profile       json.RawMessage   `json:"profile"`
	SchemaVersion int               `json:"schema_version"`
	Outdated      bool              `json:"outdated"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type OAuthProvider string

const (
	GoogleIdentityProvider OAuthProvider = "google"
	GithubIdentityProvider OAuthProvider = "github"
)

type ActorExternalIdentities struct {
	ID                    uuid.UUID     `json:"id"`
	ActorID               uuid.UUID     `json:"actor_id"`
	Provider              OAuthProvider `json:"provider"`
	Subject               string        `json:"subject"`
	Email                 *string       `json:"email"`
	EncryptedAccessToken  *string       `json:"-"`
	EncryptedRefreshToken *string       `json:"-"`
	TokenExpiresAt        *time.Time    `json:"token_expires_at"`
	CreatedAt             time.Time     `json:"created_at"`
	UpdatedAt             time.Time     `json:"updated_at"`
}

type CreateActorInput struct {
	ProjectID  *uuid.UUID `json:"project_id"`
	AuthMethod AuthMethod `json:"auth_method" validate:"required,oneof=password api_key"`
	Type       ActorType  `json:"type"        validate:"required,oneof=human service machine"`
	Email      *string    `json:"email"`
}
