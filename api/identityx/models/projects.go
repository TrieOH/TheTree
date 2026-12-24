package models

import (
	"encoding/json"
	"time"
	"uuid"

	"IdentityX/internal/taxid"
)

type Project struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	OwnerID        uuid.UUID  `json:"owner_id"`
	BrandSlug      string     `json:"brand_slug"      validate:"required,min=3,max=32"`
	Name           string     `json:"name"            validate:"required,min=3"`
	Description    string     `json:"description"`
	LogoURL        *string    `json:"logo_url"`
	// SupportEmail is where the project's users can write to. Its members
	// see it; the directory doesn't show it.
	SupportEmail *string `json:"support_email"`
	// SupportEmailConfirmedAt is when somebody who reads that address said so
	// with the link sent to it. Another address starts without.
	SupportEmailConfirmedAt *time.Time `json:"support_email_confirmed_at"`
	// DataProtectionContact is public with the project's privacy policy.
	DataProtectionContact *DataProtectionContact `db:",optional" json:"data_protection_contact"`
	DataProtectionName    *string                `json:"-"`
	DataProtectionEmail   *string                `json:"-"`
	// ShowOnProfile puts a personal project on its owner's public profile.
	ShowOnProfile    bool       `json:"show_on_profile"`
	Domain           *string    `json:"domain"`
	DomainVerifiedAt *time.Time `json:"domain_verified_at"`
	// DomainToken is the challenge value behind DomainRecord.
	DomainToken         *string         `json:"-"`
	DomainCheckedAt     *time.Time      `json:"domain_checked_at"`
	DomainCheckFailedAt *time.Time      `json:"domain_check_failed_at"`
	DomainRecord        *DomainRecord   `db:",optional"                  json:"domain_record"`
	Metadata            json.RawMessage `json:"metadata"`
	CreatedAt           time.Time       `json:"created_at"`
	DeactivatedAt       *time.Time      `json:"deactivated_at,omitempty"`
	DeletedAt           *time.Time      `json:"deleted_at"`
}

// DomainRecord is the DNS record a project creates to prove its domain.
type DomainRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// The challenge record's label never clashes with the host's own records (a
// CNAME, say).
const (
	domainRecordPrefix = "_identityx-challenge."
	domainValuePrefix  = "idx-verify="
)

// ChallengeRecord is the TXT record proving domain with token.
func ChallengeRecord(domain, token string) DomainRecord {
	return DomainRecord{Type: "TXT", Name: domainRecordPrefix + domain, Value: domainValuePrefix + token}
}

// Derive fills the DNS record of a project that has a domain to prove, and
// the contact of one that has it.
func (p *Project) Derive() {
	if p.DataProtectionName != nil && p.DataProtectionEmail != nil {
		p.DataProtectionContact = &DataProtectionContact{Name: *p.DataProtectionName, Email: *p.DataProtectionEmail}
	}
	if p.Domain != nil && p.DomainToken != nil {
		p.DomainRecord = new(ChallengeRecord(*p.Domain, *p.DomainToken))
	}
}

// VerifiedDomain is the domain the project holds verified, or nil.
func (p *Project) VerifiedDomain() *string {
	if p == nil || p.DomainVerifiedAt == nil {
		return nil
	}
	return p.Domain
}

type ProjectRole string

const (
	ProjectRoleMember ProjectRole = "member"
	ProjectRoleAdmin  ProjectRole = "admin"
	ProjectRoleOwner  ProjectRole = "owner"
)

func (r ProjectRole) Rank() int {
	switch r {
	case ProjectRoleMember:
		return 0
	case ProjectRoleAdmin:
		return 1
	case ProjectRoleOwner:
		return 2
	default:
		return 0
	}
}

func (r ProjectRole) String() string { return string(r) }

type ProjectMember struct {
	ProjectID uuid.UUID       `json:"project_id"`
	ActorID   uuid.UUID       `json:"actor_id"`
	Role      ProjectRole     `json:"role"`
	Metadata  json.RawMessage `json:"metadata"`
	JoinedAt  time.Time       `json:"joined_at"`
	// Inherited marks a role that comes from the project's organization.
	Inherited bool    `db:",optional" json:"inherited"`
	Email     *string `db:",optional" json:"email"`
	Handle    *string `db:",optional" json:"handle"`
	PfpURL    *string `db:",optional" json:"pfp_url"`
}

type ProjectOAuthProviders struct {
	ID                    uuid.UUID     `json:"id"`
	ProjectID             uuid.UUID     `json:"project_id"`
	Provider              OAuthProvider `json:"provider"`
	ClientID              string        `json:"client_id"`
	EncryptedClientSecret string        `json:"-"`
	CallbackURL           string        `json:"callback_url"`
	Scopes                []string      `json:"scopes"`
	Enabled               bool          `json:"enabled"`
	CreatedAt             time.Time     `json:"created_at"`
	UpdatedAt             time.Time     `json:"updated_at"`
}

type CreateProjectInput struct {
	OrganizationID *uuid.UUID
	Name           string
	Domain         *string
	BrandSlug      string
	LogoURL        *string
	Description    *string
	SupportEmail   *string
	// LegalName and TaxID say who answers for the project. They come
	// together.
	LegalName *string
	TaxID     *string
	// AgreementVersion is the version of the project agreement whose box the
	// caller ticked.
	AgreementVersion *string
	// AgreementLanguage is the one they read it in; nil is Portuguese.
	AgreementLanguage *LegalLanguage
}

type UpdateProjectInput struct {
	ProjectID     uuid.UUID
	Name          *string
	LogoURL       *string
	Description   *string
	SupportEmail  *string
	ShowOnProfile *bool
}

// ProjectLegalIdentity is who answers for a project, as its owner sees it.
type ProjectLegalIdentity struct {
	LegalName string     `json:"legal_name"`
	TaxIDType taxid.Type `json:"tax_id_type"`
	// TaxID prints masked, in JSON too.
	TaxID     taxid.ID  `json:"tax_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

// StoredLegalIdentity is a ProjectLegalIdentity at rest.
type StoredLegalIdentity struct {
	ProjectID      uuid.UUID
	LegalName      string
	TaxIDType      taxid.Type
	EncryptedTaxID string
	UpdatedAt      time.Time
}

type SetProjectLegalIdentityInput struct {
	ProjectID uuid.UUID
	LegalName string
	TaxID     string
}

// ListedProject is what the public directory shows of a project, and all it
// ever shows.
type ListedProject struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	LogoURL     *string   `json:"logo_url"`
	// Domain is nil unless it's verified.
	Domain *string `json:"domain"`
	// Verified is about the project, not its domain (ADR-0034).
	Verified bool `json:"verified"`
}

// ListedProjectPage is a project's own page in the directory. The two paths
// are nil when the document isn't published.
type ListedProjectPage struct {
	ListedProject

	TermsPath         *string `db:",optional" json:"terms_path"`
	PrivacyPolicyPath *string `db:",optional" json:"privacy_policy_path"`

	HasTerms         bool `json:"-"`
	HasPrivacyPolicy bool `json:"-"`
}

// Derive fills the paths.
func (p *ListedProjectPage) Derive() {
	documents := "/projects/" + p.ID.String() + "/legal-documents/"
	if p.HasTerms {
		p.TermsPath = new(documents + string(LegalTerms))
	}
	if p.HasPrivacyPolicy {
		p.PrivacyPolicyPath = new(documents + string(LegalPrivacyPolicy))
	}
}

type ListedProjectList struct {
	Items []ListedProject `json:"items"`
	// NextCursor is nil on the last page.
	NextCursor *uuid.UUID `json:"next_cursor"`
}

type ListListedProjectsInput struct {
	Q      *string
	Cursor *uuid.UUID
	Limit  *int
}

type PublicProject struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	BrandSlug string    `json:"brand_slug"`
	LogoURL   *string   `json:"logo_url"`
	CreatedAt time.Time `json:"created_at"`
}

type PublicOrgProjects struct {
	OrganizationID uuid.UUID
	Visibility     ProfileVisibility
	Items          []PublicProject
}

type RemoveProjectMemberInput struct {
	ActorEmail string    `json:"actor_email"`
	ProjectID  uuid.UUID `json:"project_id"`
}

type UpdateProjectMemberRoleInput struct {
	ProjectID uuid.UUID   `json:"project_id"`
	ActorID   uuid.UUID   `json:"actor_id"`
	Role      ProjectRole `json:"role"`
}

// TransferProjectInput targets either an organization or a personal owner;
// exactly one of TargetOrganizationID or TargetActorID must be set.
type TransferProjectInput struct {
	ProjectID            uuid.UUID  `json:"project_id"`
	TargetOrganizationID *uuid.UUID `json:"target_organization_id"`
	TargetActorID        *uuid.UUID `json:"target_actor_id"`
}
