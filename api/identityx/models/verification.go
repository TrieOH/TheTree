package models

import (
	"time"
	"uuid"
)

// A project that isn't verified takes UserLimit people (ADR-0034).
const (
	UserLimit = 50
	// UserLimitWarnAt is how many people the owner is warned at. The warning
	// goes out again only after the project had fewer than UserLimitRearmBelow,
	// so that people coming and going around it don't repeat it.
	UserLimitWarnAt     = 40
	UserLimitRearmBelow = 35
)

const day = 24 * time.Hour

const (
	// LapseGrace is how long a verified project that lost a requirement goes
	// on without the limit.
	LapseGrace = 30 * day
	// LapseGraceRearm is how long it has to be verified before losing one
	// gives it a whole LapseGrace again. Before that, it only has what was
	// left of the last one.
	LapseGraceRearm = 30 * day
	// GraceReminder is how long before a grace ends its owner is reminded.
	GraceReminder = 5 * day
)

// DataProtectionContact is whom a project's users ask about their data.
// @ Whom a project's users ask about their data. Public with the project's
// @ privacy policy.
type DataProtectionContact struct {
	// @ Plain text. Never render it as HTML.
	Name  string `json:"name"`
	Email string `json:"email"`
}

// @ Request body for a project's data protection contact.
type SetDataProtectionContactInput struct {
	ProjectID uuid.UUID `json:"-"`
	// @ A person or a team. Public.
	Name string `json:"name" validate:"required,max=200" example:"Data protection team"`
	// @ Public.
	Email string `json:"email" validate:"required" example:"privacy@my-project.example.com"`
}

// ProjectRequirement is something a project needs to be verified.
// @ - `verified_domain`: its domain is verified.
// @ - `terms` and `privacy_policy`: published and not withdrawn. The first
// @   version counts right away, before it takes effect.
// @ - `legal_identity`: the legal name and CPF or CNPJ of who answers for
// @   it.
// @ - `support_email`: it has one, and it's confirmed.
// @ - `data_protection_contact`: it has one.
// @ - `agreement`: its owner stands as `accepted`, `migrated` or `exempt`
// @   with the project agreement (`GET /projects/{project_id}/agreement`).
type ProjectRequirement string

const (
	RequiresVerifiedDomain        ProjectRequirement = "verified_domain"
	RequiresTerms                 ProjectRequirement = "terms"
	RequiresPrivacyPolicy         ProjectRequirement = "privacy_policy"
	RequiresLegalIdentity         ProjectRequirement = "legal_identity"
	RequiresSupportEmail          ProjectRequirement = "support_email"
	RequiresDataProtectionContact ProjectRequirement = "data_protection_contact"
	RequiresAgreement             ProjectRequirement = "agreement"
)

// Name is the requirement as an email says it.
func (r ProjectRequirement) Name() string {
	switch r {
	case RequiresVerifiedDomain:
		return "a verified domain"
	case RequiresTerms:
		return "published terms of service"
	case RequiresPrivacyPolicy:
		return "a published privacy policy"
	case RequiresLegalIdentity:
		return "the legal name and CPF or CNPJ of who answers for it"
	case RequiresSupportEmail:
		return "a confirmed support email"
	case RequiresDataProtectionContact:
		return "a data protection contact"
	case RequiresAgreement:
		return "the project agreement, accepted by its owner"
	}
	return string(r)
}

// RequirementStatus is one line of the checklist.
type RequirementStatus struct {
	Requirement ProjectRequirement `json:"requirement"`
	Met         bool               `json:"met"`
}

// ProjectStanding is what an active project has of the requirements, as the
// store sees it now.
type ProjectStanding struct {
	ProjectID    uuid.UUID
	ProjectName  string
	OwnerID      uuid.UUID
	Requirements []RequirementStatus `db:",optional"`
	// Blocked is a project nobody can enter because of a ban.
	Blocked bool

	VerifiedDomain        bool
	Terms                 bool
	PrivacyPolicy         bool
	LegalIdentity         bool
	SupportEmail          bool
	DataProtectionContact bool
	Agreement             bool
}

// Derive lists the requirements, in the order of the checklist.
func (s *ProjectStanding) Derive() {
	s.Requirements = []RequirementStatus{
		{RequiresVerifiedDomain, s.VerifiedDomain},
		{RequiresTerms, s.Terms},
		{RequiresPrivacyPolicy, s.PrivacyPolicy},
		{RequiresLegalIdentity, s.LegalIdentity},
		{RequiresSupportEmail, s.SupportEmail},
		{RequiresDataProtectionContact, s.DataProtectionContact},
		{RequiresAgreement, s.Agreement},
	}
}

// Missing are the requirements it doesn't meet.
func (s *ProjectStanding) Missing() []ProjectRequirement {
	var out []ProjectRequirement
	for _, r := range s.Requirements {
		if !r.Met {
			out = append(out, r.Requirement)
		}
	}
	return out
}

// Verified is whether it meets them all.
func (s *ProjectStanding) Verified() bool { return len(s.Missing()) == 0 }

// @ Why the limit waits.
type GraceReason string

const (
	// GraceExistingProject is for the projects from before the limit.
	GraceExistingProject GraceReason = "existing_project"
	// GraceRequirementLost is for a verified project that isn't any more.
	GraceRequirementLost GraceReason = "requirement_lost"
)

// VerificationState is what was last seen of a project's verification, its
// grace, and what its owner was told. The zero value is a project that was
// never verified and has no grace.
type VerificationState struct {
	Verified      bool
	VerifiedSince *time.Time
	GraceReason   *GraceReason
	// GraceEndsAt stays once the project is verified, when the grace itself is
	// over: losing a requirement again soon goes on with it.
	GraceEndsAt     *time.Time
	GraceToldAt     *time.Time
	GraceRemindedAt *time.Time
	// LapsedAt is when the last whole LapseGrace began.
	LapsedAt      *time.Time
	LimitWarnedAt *time.Time
}

// InGrace is whether the project goes on without the limit though it isn't
// verified.
func (s *VerificationState) InGrace(now time.Time) bool {
	return !s.Verified && s.GraceEndsAt != nil && s.GraceEndsAt.After(now)
}

// VerificationNotice is what an owner is told about their project's
// verification.
type VerificationNotice string

const (
	NoticeGraceStarted     VerificationNotice = "grace_started"
	NoticeVerificationLost VerificationNotice = "verification_lost"
	NoticeGraceEnding      VerificationNotice = "grace_ending"
	NoticeUserLimit        VerificationNotice = "user_limit"
)

// Advance brings the state up to date with whether the project meets every
// requirement now and how many people it has, and returns what its owner has
// to be told, empty for nothing. since is when a requirement started to fail,
// if that is known to be before now.
func (s *VerificationState) Advance(met bool, people int, since *time.Time, now time.Time) VerificationNotice {
	switch {
	case met && s.Verified:
		return ""
	case met:
		s.Verified, s.VerifiedSince, s.LimitWarnedAt = true, &now, nil
		return ""
	case s.Verified:
		s.lapse(since, now)
		if !s.InGrace(now) && people >= UserLimitWarnAt {
			s.LimitWarnedAt = &now // the notice says it
		}
		return NoticeVerificationLost
	case s.InGrace(now):
		return s.graceNotice(now)
	}
	if people < UserLimitRearmBelow {
		s.LimitWarnedAt = nil
	}
	if people < UserLimitWarnAt || s.LimitWarnedAt != nil {
		return ""
	}
	s.LimitWarnedAt = &now
	return NoticeUserLimit
}

// lapse ends the verification, and starts a grace or goes on with the last.
func (s *VerificationState) lapse(since *time.Time, now time.Time) {
	began := now
	if since != nil && since.Before(began) {
		began = *since
	}
	if s.VerifiedSince != nil && s.VerifiedSince.After(began) {
		began = *s.VerifiedSince
	}
	if s.LapsedAt == nil || s.VerifiedSince == nil || began.Sub(*s.VerifiedSince) >= LapseGraceRearm {
		s.LapsedAt = &began
		ends := began.Add(LapseGrace)
		// What is left of the 60 days of an older project may be longer.
		if s.GraceEndsAt == nil || ends.After(*s.GraceEndsAt) {
			s.GraceEndsAt = &ends
		}
	}
	s.Verified, s.VerifiedSince, s.GraceReason = false, nil, new(GraceRequirementLost)
	s.GraceToldAt, s.GraceRemindedAt = &now, nil
	s.skipReminder(now)
}

func (s *VerificationState) graceNotice(now time.Time) VerificationNotice {
	if s.GraceToldAt == nil {
		s.GraceToldAt = &now
		s.skipReminder(now)
		return NoticeGraceStarted
	}
	if s.GraceRemindedAt != nil || s.GraceEndsAt.Sub(now) > GraceReminder {
		return ""
	}
	s.GraceRemindedAt = &now
	return NoticeGraceEnding
}

// skipReminder leaves the reminder out when the notice that goes out now
// already comes that late.
func (s *VerificationState) skipReminder(now time.Time) {
	if s.GraceEndsAt.Sub(now) <= GraceReminder {
		s.GraceRemindedAt = &now
	}
}

// VerificationGrace is a grace in effect, as the project's admins see it.
type VerificationGrace struct {
	Reason GraceReason `json:"reason"`
	EndsAt time.Time   `json:"ends_at"`
}

// ProjectVerification is the checklist, for a project's owner and admins.
// @ Where a project stands with verification.
type ProjectVerification struct {
	// @ Whether it meets every requirement. A grace doesn't count.
	Verified bool `json:"verified"`
	// @ Every requirement, met or not.
	Requirements []RequirementStatus `json:"requirements"`
	// @ Null when there is none.
	Grace *VerificationGrace `json:"grace"`
	// @ The people with an account in the project, as the limit counts them.
	Users int `json:"users"`
	// @ How many a project that isn't verified takes.
	UserLimit int `json:"user_limit"`
	// SignUpsOpen is whether the limit lets one more person in.
	// @ Whether the limit lets one more person in. A ban or a late
	// @ agreement closes a project apart from this.
	SignUpsOpen bool `json:"sign_ups_open"`
}

// The in-app notifications of verification, for the project's owner.
const (
	NotificationVerificationGrace       = "project_verification_grace"
	NotificationVerificationLost        = "project_verification_lost"
	NotificationVerificationGraceEnding = "project_verification_grace_ending"
	NotificationUserLimit               = "project_user_limit"
)
