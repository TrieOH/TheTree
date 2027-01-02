package models

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
	"github.com/TrieOH/ts/kit/types"
)

// @ An IdentityX workspace under an organization.
type Project struct {
	ID uuid.UUID `json:"id"`
	// @ Organization this project belongs to, if any.
	OrganizationID *uuid.UUID `json:"organization_id"`
	OwnerID        uuid.UUID  `json:"owner_id"`
	BrandSlug      string     `json:"brand_slug"      validate:"required,min=3,max=32"`
	Name           string     `json:"name"            validate:"required,min=3"`
	// @ What the project is, in public. Empty when it has none.
	Description string `json:"description"`
	// @ Optional project logo URL.
	LogoURL *string `json:"logo_url"`
	// SupportEmail is where the project's users can write to. Its members
	// see it; the directory doesn't show it.
	// @ Where the project's users can write to. The project's members see
	// @ it; the public directory doesn't show it.
	SupportEmail *string `json:"support_email"`
	// SupportEmailConfirmedAt is when somebody who reads that address said so
	// with the link sent to it. Another address starts without.
	// @ When the support email was confirmed with the link sent to it.
	// @ Changing the address clears it.
	SupportEmailConfirmedAt *time.Time `json:"support_email_confirmed_at"`
	// DataProtectionContact is public with the project's privacy policy.
	// @ Whom to ask about the project's data. Public with its privacy policy.
	DataProtectionContact *DataProtectionContact `db:",optional" json:"data_protection_contact"`
	DataProtectionName    *string                `json:"-"`
	DataProtectionEmail   *string                `json:"-"`
	// ShowOnProfile puts a personal project on its owner's public profile.
	// @ Whether a personal project is on its owner's public profile.
	ShowOnProfile bool `json:"show_on_profile"`
	// @ The project's domain, a bare hostname. Verified only when
	// @ `domain_verified_at` is set.
	Domain *string `json:"domain" validate:"omitempty,hostname_rfc1123"`
	// @ When the domain was verified; null while unverified.
	DomainVerifiedAt *time.Time `json:"domain_verified_at"`
	// DomainToken is the challenge value behind DomainRecord.
	DomainToken *string `json:"-"`
	// @ When the domain's record was last checked.
	DomainCheckedAt *time.Time `json:"domain_checked_at"`
	// @ Set while a verified domain fails its daily re-check: the start
	// @ of its 7-day grace period. A passing check clears it; at the end
	// @ of the grace period the domain goes back to unverified.
	DomainCheckFailedAt *time.Time `json:"domain_check_failed_at"`
	// @ The TXT record that proves the domain; null when no domain is set.
	DomainRecord  *DomainRecord   `db:",optional"                  json:"domain_record"`
	Metadata      json.RawMessage `json:"metadata"`
	CreatedAt     time.Time       `json:"created_at"`
	DeactivatedAt *time.Time      `json:"deactivated_at,omitempty"`
	DeletedAt     *time.Time      `json:"deleted_at"`
}

// DomainRecord is the DNS record a project creates to prove its domain.
// @ A DNS record to create.
type DomainRecord struct {
	Type  string `json:"type"  example:"TXT"`
	Name  string `json:"name"  example:"_identityx-challenge.payssage.trieoh.com"`
	Value string `json:"value" example:"idx-verify=3q2-7w..."`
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

// @ Membership of an actor in a project.
type ProjectMember struct {
	ProjectID uuid.UUID       `json:"project_id"`
	ActorID   uuid.UUID       `json:"actor_id"`
	Role      ProjectRole     `json:"role"`
	Metadata  json.RawMessage `json:"metadata"`
	JoinedAt  time.Time       `json:"joined_at"`
	// Inherited marks a role that comes from the project's organization.
	// @ True when the role comes from the project's organization, not a membership in
	// @ the project itself.
	Inherited bool `db:",optional" json:"inherited"`
	// @ Member's email address, if any.
	Email *string `db:",optional" json:"email" validate:"omitempty,email"`
	// @ Member's profile handle, if set.
	Handle *string `db:",optional" json:"handle"`
	// @ Member's profile picture URL, if set.
	PfpURL *string `db:",optional" json:"pfp_url"`
}

type ProjectOAuthProviders struct {
	ID        uuid.UUID     `json:"id"`
	ProjectID uuid.UUID     `json:"project_id"`
	Provider  OAuthProvider `json:"provider"`
	// @ The provider-side client ID. The secret is never returned.
	ClientID              string `json:"client_id"`
	EncryptedClientSecret string `json:"-"`
	// @ The provider redirect URI this project registered, called back after consent.
	CallbackURL string   `json:"callback_url" validate:"url"`
	Scopes      []string `json:"scopes"`
	// @ Whether new logins via this provider are accepted.
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// @ Request body for project creation.
type CreateProjectInput struct {
	// @ Organization to create the project in. Omit for a project of your own.
	OrganizationID *uuid.UUID `json:"organization_id"`
	Name           string     `json:"name"            validate:"required,min=3" example:"My Project"`
	// @ Hostname to register, unverified. A URL is stripped to its host.
	Domain *string `json:"domain" example:"my-project.example.com"`
	// @ Unique slug used in branding and URLs.
	BrandSlug BrandSlug `json:"brand_slug" validate:"required" example:"myproject"`
	// @ Optional project logo URL.
	LogoURL *types.Image `json:"logo_url"`
	// @ What the project is. It's public.
	Description *string `json:"description" validate:"omitempty,max=500" example:"What it does, in a sentence."`
	// @ Where the project's users can write to.
	SupportEmail *string `json:"support_email" example:"help@my-project.example.com"`
	// LegalName and TaxID say who answers for the project. They come
	// together.
	// @ The person or company that answers for the project. Goes with `tax_id`.
	LegalName *string `json:"legal_name" validate:"omitempty,max=200"`
	// @ Their CPF or CNPJ, with or without punctuation. It's stored
	// @ encrypted, and only the owner sees it, masked.
	TaxID *string `json:"tax_id"`
	// AgreementVersion is the version of the project agreement whose box the
	// caller ticked.
	// @ The version of the project agreement whose box the caller ticked,
	// @ like `1.0`. Never send it without a tick.
	AgreementVersion *string `json:"agreement_version" example:"1.0"`
	// AgreementLanguage is the one they read it in; nil is Portuguese.
	// @ The language the agreement was shown in, `pt` when left out.
	AgreementLanguage *LegalLanguage `json:"agreement_language"`
}

// @ Request body for updating a project.
type UpdateProjectInput struct {
	ProjectID uuid.UUID                `json:"-"`
	Name      *string                  `json:"name"              validate:"omitempty,min=3"`
	LogoURL   patch.Field[types.Image] `json:"logo_url,omitzero"`
	// @ What the project is, in public.
	Description patch.Field[string] `json:"description,omitzero" validate:"omitempty,max=500"`
	// @ Where the project's users can write to.
	SupportEmail *string `json:"support_email"`
	// @ Whether a personal project is on its owner's public profile.
	ShowOnProfile *bool `json:"show_on_profile"`
}

// ProjectLegalIdentity is who answers for a project, as its owner sees it.
// @ Who answers for a project.
type ProjectLegalIdentity struct {
	LegalName string `json:"legal_name"`
	// @type string
	TaxIDType types.TaxIDType `json:"tax_id_type" validate:"oneof=cpf cnpj"`
	// TaxID prints masked, in JSON too.
	// @ Always masked, like `**.***.***/0001-81`.
	// @type string
	TaxID     types.TaxID `json:"tax_id"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// StoredLegalIdentity is a ProjectLegalIdentity at rest.
type StoredLegalIdentity struct {
	ProjectID      uuid.UUID
	LegalName      string
	TaxIDType      types.TaxIDType
	EncryptedTaxID string
	UpdatedAt      time.Time
}

// @ Request body for setting who answers for a project.
type SetProjectLegalIdentityInput struct {
	ProjectID uuid.UUID `json:"-"`
	LegalName string    `json:"legal_name" validate:"required,max=200"`
	// @ A CPF or CNPJ, with or without punctuation.
	TaxID string `json:"tax_id" validate:"required"`
}

// ListedProject is what the public directory shows of a project, and all it
// ever shows.
// @ All that is public of a project.
type ListedProject struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// @ Empty when the project has none.
	Description string  `json:"description"`
	LogoURL     *string `json:"logo_url"`
	// Domain is nil unless it's verified.
	// @ The verified domain, null without one.
	Domain *string `json:"domain"`
	// Verified is about the project, not its domain (ADR-0034).
	// @ Whether the project meets every requirement of verification, and not only the
	// @ one of its domain.
	Verified bool `json:"verified"`
}

// ListedProjectPage is a project's own page in the directory. The two paths
// are nil when the document isn't published.
// @ A project's public page.
type ListedProjectPage struct {
	ListedProject

	// @ Where this API has the project's terms of service, null when none was
	// @ published.
	TermsPath *string `db:",optional" json:"terms_path"`
	// @ Where this API has the project's privacy policy, null when none was published.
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

// @ One page of the directory.
type ListedProjectList struct {
	Items []ListedProject `json:"items"`
	// NextCursor is nil on the last page.
	// @ Send it as `cursor` for the next page. Null on the last one.
	NextCursor *uuid.UUID `json:"next_cursor"`
}

// @ Public summary of a project on a profile.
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

// @ Request body for removing a project member.
type RemoveProjectMemberInput struct {
	ActorEmail types.Email `json:"actor_email" validate:"required" example:"user@example.com"`
	ProjectID  uuid.UUID   `json:"-"`
	// @ Also revokes the API keys they made for the services and machines of
	// @ the project. Default false.
	RevokeAPIKeys *bool `json:"revoke_api_keys"`
}

// @ Request body for updating a project member's role.
type UpdateProjectMemberRoleInput struct {
	ProjectID uuid.UUID   `json:"-"`
	ActorID   uuid.UUID   `json:"-"`
	Role      ProjectRole `json:"role" validate:"required,oneof=member admin owner"`
}

// TransferProjectInput targets either an organization or a personal owner;
// exactly one of TargetOrganizationID or TargetActorID must be set.
// @ Request body for transferring a project. Provide exactly one of
// @ `target_organization_id` or `target_actor_id`.
type TransferProjectInput struct {
	ProjectID            uuid.UUID  `json:"-"`
	TargetOrganizationID *uuid.UUID `json:"target_organization_id"`
	TargetActorID        *uuid.UUID `json:"target_actor_id"`
}
