package models

import (
	"encoding/json"
	"time"
	"uuid"
)

// AuthMethod records how an actor was first created. It is informative
// only (ADR-0027): a human can hold a password and linked OAuth identities
// at once, and lookups never depend on it. The values match the
// chk_actors_auth_method constraint.
type AuthMethod string

const (
	PasswordAuthMethod AuthMethod = "password"
	APIKeyAuthMethod   AuthMethod = "api_key"
	GoogleAuthMethod   AuthMethod = "google"
	GithubAuthMethod   AuthMethod = "github"
)

type ActorType string

const (
	HumanActorType   ActorType = "human"
	ServiceActorType ActorType = "service"
	MachineActorType ActorType = "machine"
)

// AccountDeactivationGraceWindow is the 30-day period during which a
// deactivated account (and its paused personal projects) can be reactivated
// by signing back in. Past this window, login is rejected and the daily LGPD
// purge job permanently deletes the account.
const AccountDeactivationGraceWindow = 30 * 24 * time.Hour

type Actor struct {
	ID            uuid.UUID        `json:"id"`
	ProjectID     *uuid.UUID       `json:"project_id"`
	AuthMethod    AuthMethod       `json:"auth_method"`
	VerifiedAt    *time.Time       `json:"verified_at"`
	PasswordHash  *string          `json:"-"`
	Email         *string          `json:"email"`
	Type          ActorType        `json:"type"`
	Metadata      *json.RawMessage `json:"metadata"`
	LastLoginAt   *time.Time       `json:"last_login_at,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
	DeactivatedAt *time.Time       `json:"deactivated_at,omitempty"`
	DeletedAt     *time.Time       `json:"deleted_at"`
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
	Kind           ProfileKind       `db:",optional"                   json:"kind"`
	ActorID        *uuid.UUID        `json:"actor_id,omitempty"`
	ActorProjectID *uuid.UUID        `json:"-"`
	OrganizationID *uuid.UUID        `json:"organization_id,omitempty"`
	Name           *string           `db:"organization_name"           json:"name,omitempty"`
	Handle         *string           `json:"handle"`
	PfpURL         *string           `json:"pfp_url"`
	Visibility     ProfileVisibility `json:"visibility"`
	Profile        json.RawMessage   `json:"profile"`
	SchemaVersion  int               `json:"schema_version"`
	Outdated       bool              `json:"outdated"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// Derive says whose profile it is.
func (p *HandleProfile) Derive() {
	p.Kind = ProfileKindActor
	if p.OrganizationID != nil {
		p.Kind = ProfileKindOrganization
	}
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

// AccountDataExport is the LGPD personal data portability bundle returned by
// GET /me/export. Sensitive credentials (password hashes, OAuth access/refresh
// tokens) are never included.
type AccountDataExport struct {
	ExportedAt         time.Time                        `json:"exported_at"`
	Actor              ExportedActor                    `json:"actor"`
	Profile            *ActorProfile                    `json:"profile"`
	ExternalIdentities []ExportedExternalIdentity       `json:"external_identities"`
	Organizations      []ExportedOrganizationMembership `json:"organizations"`
	Projects           []ExportedProjectMembership      `json:"projects"`
	LegalAcceptances   []ExportedLegalAcceptance        `json:"legal_acceptances"`
	Notifications      []ExportedNotification           `json:"notifications"`
	AuditLog           []AuditEntry                     `json:"audit_log"`
}

type ExportedActor struct {
	ID            uuid.UUID  `json:"id"`
	ProjectID     *uuid.UUID `json:"project_id"`
	Email         *string    `json:"email"`
	AuthMethod    AuthMethod `json:"auth_method"`
	Type          ActorType  `json:"type"`
	VerifiedAt    *time.Time `json:"verified_at"`
	LastLoginAt   *time.Time `json:"last_login_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeactivatedAt *time.Time `json:"deactivated_at"`
}

type ExportedExternalIdentity struct {
	Provider  OAuthProvider `json:"provider"`
	Email     *string       `json:"email"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

type ExportedOrganizationMembership struct {
	OrganizationID uuid.UUID        `json:"organization_id"`
	Name           string           `json:"name"`
	Slug           string           `json:"slug"`
	Role           OrganizationRole `json:"role"`
	JoinedAt       time.Time        `json:"joined_at"`
}

type ExportedProjectMembership struct {
	ProjectID uuid.UUID   `json:"project_id"`
	Name      string      `json:"name"`
	BrandSlug string      `json:"brand_slug"`
	Role      ProjectRole `json:"role"`
	JoinedAt  time.Time   `json:"joined_at"`
}

type ExportedLegalAcceptance struct {
	ProjectID   *uuid.UUID            `json:"project_id"`
	Kind        LegalDocumentKind     `json:"kind"`
	Version     LegalVersion          `json:"version"`
	Language    LegalLanguage         `json:"language"`
	ContentHash string                `json:"content_hash"`
	Source      LegalAcceptanceSource `json:"source"`
	AcceptedAt  time.Time             `json:"accepted_at"`
}

type ExportedNotification struct {
	ID        uuid.UUID            `json:"id"`
	Kind      string               `json:"kind"`
	Category  NotificationCategory `json:"category"`
	Payload   json.RawMessage      `json:"payload"`
	ReadAt    *time.Time           `json:"read_at"`
	CreatedAt time.Time            `json:"created_at"`
}
