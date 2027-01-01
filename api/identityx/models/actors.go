package models

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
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

// @ The kind of actor this identity represents.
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

// @ A human, service, or machine identity.
type Actor struct {
	ID uuid.UUID `json:"id"`
	// @ Project this actor is scoped to, if any.
	ProjectID *uuid.UUID `json:"project_id"`
	// @ How this actor authenticates.
	AuthMethod AuthMethod `json:"auth_method"`
	// @ When the actor's email was verified, if ever.
	VerifiedAt   *time.Time `json:"verified_at"`
	PasswordHash *string    `json:"-"`
	// @ Actor's email address.
	Email *string   `json:"email" validate:"omitempty,email"`
	Type  ActorType `json:"type"`
	// @ Arbitrary actor metadata.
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
// @ A resolved actor or organization profile returned by handle lookup.
type HandleProfile struct {
	// @ Whether this profile belongs to an actor or an organization.
	Kind ProfileKind `db:",optional" json:"kind"`
	// @ Set when `kind` is `actor`.
	ActorID        *uuid.UUID `json:"actor_id,omitempty"`
	ActorProjectID *uuid.UUID `json:"-"`
	// @ Set when `kind` is `organization`.
	OrganizationID *uuid.UUID `json:"organization_id,omitempty"`
	// @ Organization display name. Set when `kind` is `organization`.
	Name          *string           `db:"organization_name" json:"name,omitempty"`
	Handle        *string           `json:"handle"`
	PfpURL        *string           `json:"pfp_url"`
	Visibility    ProfileVisibility `json:"visibility"`
	Profile       json.RawMessage   `json:"profile"`
	SchemaVersion int               `json:"schema_version"`
	Outdated      bool              `json:"outdated"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// Derive says whose profile it is.
func (p *HandleProfile) Derive() {
	p.Kind = ProfileKindActor
	if p.OrganizationID != nil {
		p.Kind = ProfileKindOrganization
	}
}

// HandleAvailability is the response returned by GET /profiles/handles/{handle}:available.
// @ Result of a handle availability check.
type HandleAvailability struct {
	Available bool `json:"available"`
}

// ActorProfile is a single profile document per actor. SchemaVersion points
// at the profile schema version the document was validated against;
// Outdated flags documents that no longer validate against the active
// schema and were not migrated (admin resolves them manually).
// @ An actor's profile payload.
type ActorProfile struct {
	ActorID uuid.UUID `json:"actor_id"`
	// @ Unique handle for the profile. Null when not set.
	Handle *string `json:"handle"`
	// @ Profile picture URL, first-class column. Null when not set.
	PfpURL *string `json:"pfp_url"`
	// @ Whether the profile is publicly visible or private.
	Visibility ProfileVisibility `json:"visibility"`
	// @ The profile data, validated against the active profile schema.
	Profile json.RawMessage `json:"profile"`
	// @ Profile schema version the profile was validated against.
	SchemaVersion int `json:"schema_version"`
	// @ Whether the profile failed to migrate to the active schema.
	Outdated  bool      `json:"outdated"`
	UpdatedAt time.Time `json:"updated_at"`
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

// @ Request body for actor creation.
type CreateActorInput struct {
	ProjectID  *uuid.UUID `json:"-"`
	AuthMethod AuthMethod `json:"auth_method" validate:"required,oneof=password api_key"      example:"api_key"`
	Type       ActorType  `json:"type"        validate:"required,oneof=human service machine" example:"service"`
	// @ Actor's email address.
	Email *types.Email `json:"email" example:"checkout@example.com"`
}

// AccountDataExport is the LGPD personal data portability bundle returned by
// GET /me/export. Sensitive credentials (password hashes, OAuth access/refresh
// tokens) are never included.
// @ Sanitized LGPD personal data export for the authenticated human actor.
type AccountDataExport struct {
	ExportedAt         time.Time                        `json:"exported_at"`
	Actor              ExportedActor                    `json:"actor"`
	Profile            *ActorProfile                    `json:"profile"`
	ExternalIdentities []ExportedExternalIdentity       `json:"external_identities"`
	Organizations      []ExportedOrganizationMembership `json:"organizations"`
	Projects           []ExportedProjectMembership      `json:"projects"`
	LegalAcceptances   []ExportedLegalAcceptance        `json:"legal_acceptances"`
	Notifications      []ExportedNotification           `json:"notifications"`
	// @ The entries `GET /me/audit-log` lists.
	AuditLog []AuditEntry `json:"audit_log"`
}

type ExportedActor struct {
	ID            uuid.UUID  `json:"id"`
	ProjectID     *uuid.UUID `json:"project_id"`
	Email         *string    `json:"email"          validate:"omitempty,email"`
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

// @ One version of a document the account accepted, and how.
type ExportedLegalAcceptance struct {
	ProjectID *uuid.UUID        `json:"project_id"`
	Kind      LegalDocumentKind `json:"kind"`
	// @ The version accepted, like `2.1`.
	Version LegalVersion `json:"version"`
	// @ The language it was read in.
	Language LegalLanguage `json:"language"`
	// @ Hex SHA-256 of the text that was accepted.
	ContentHash string                `json:"content_hash"`
	Source      LegalAcceptanceSource `json:"source"`
	AcceptedAt  time.Time             `json:"accepted_at"`
	// @ Where it was accepted from. It's kept as proof.
	IP *string `json:"ip"`
	// @ The browser or the app it was accepted with.
	UserAgent *string `json:"user_agent"`
}

type ExportedNotification struct {
	ID        uuid.UUID            `json:"id"`
	Kind      string               `json:"kind"`
	Category  NotificationCategory `json:"category"`
	Payload   json.RawMessage      `json:"payload"`
	ReadAt    *time.Time           `json:"read_at"`
	CreatedAt time.Time            `json:"created_at"`
}
