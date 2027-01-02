package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
	"github.com/TrieOH/ts/kit/types"
)

// BanKind is what a ban is of.
type BanKind string

const (
	BanOfProject BanKind = "project"
	BanOfUser    BanKind = "user"
)

// Ban is a ban in effect. For a project, ProjectID is it. For a person,
// ActorID is their account and ProjectID the project they are a user of, nil
// for an account of IdentityX itself.
// @ A ban in effect.
type Ban struct {
	ID   uuid.UUID `json:"id"`
	Kind BanKind   `json:"kind"`
	// @ The banned project, or the project whose user is banned. Null for an
	// @ IdentityX account.
	ProjectID   *uuid.UUID `json:"project_id"`
	ProjectName *string    `json:"project_name"`
	// @ The banned account, which may be deleted by now. Null for a project.
	ActorID *uuid.UUID `json:"actor_id"`
	// Email is nil once the account is deleted.
	// @ The banned account's email. Null once the account is deleted.
	Email *string `json:"email"`
	// @ Plain text. Never render it as HTML.
	Reason string `json:"reason"`
	// BannedBy is nil for a reader who may not know.
	// @ Who banned it. Null when the caller may not know.
	BannedBy *uuid.UUID `json:"banned_by"`
	BannedAt time.Time  `json:"banned_at"`
}

// PersonBan is a ban as the person it keeps out is told about it.
type PersonBan struct {
	Reason string
	// SupportEmail is their project's, nil when it has none.
	SupportEmail *string
}

// @ A warning to a project.
type ProjectWarning struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	// @ Plain text. Never render it as HTML.
	Reason   string     `json:"reason"`
	Deadline *time.Time `json:"deadline"`
	// WarnedBy is nil for a reader who may not know.
	// @ Who gave it. Null when the caller may not know.
	WarnedBy  *uuid.UUID `json:"warned_by"`
	CreatedAt time.Time  `json:"created_at"`
}

type ReportReason string

const (
	ReportTargetsMinors  ReportReason = "targets_minors"
	ReportScam           ReportReason = "scam"
	ReportIllegalContent ReportReason = "illegal_content"
	ReportPrivacy        ReportReason = "privacy"
	ReportImpersonation  ReportReason = "impersonation"
	ReportOther          ReportReason = "other"
)

func (r ReportReason) Valid() bool {
	switch r {
	case ReportTargetsMinors, ReportScam, ReportIllegalContent, ReportPrivacy, ReportImpersonation, ReportOther:
		return true
	}
	return false
}

type ReportStatus string

const (
	ReportOpen      ReportStatus = "open"
	ReportReviewing ReportStatus = "reviewing"
	ReportResolved  ReportStatus = "resolved"
	ReportDismissed ReportStatus = "dismissed"
)

func (s ReportStatus) Valid() bool {
	switch s {
	case ReportOpen, ReportReviewing, ReportResolved, ReportDismissed:
		return true
	}
	return false
}

// Report is what somebody reported about a project. Website, Details and
// ContactEmail are what a stranger typed.
// @ A report about a project.
type Report struct {
	ID uuid.UUID `json:"id"`
	// ProjectID is the project named, which may not exist, or the one the
	// website belongs to.
	// @ The project named, or the one whose verified domain the website
	// @ is. Null when the website matched none.
	ProjectID *uuid.UUID `json:"project_id"`
	// @ Null when there is no such project.
	ProjectName *string `json:"project_name"`
	// @ The host reported.
	Website *string      `json:"website"`
	Reason  ReportReason `json:"reason"`
	// @ Plain text a stranger typed. Never render it as HTML.
	Details string `json:"details"`
	// @ What the reporter typed. Nothing proves it's theirs.
	ContactEmail *string      `json:"contact_email"`
	Status       ReportStatus `json:"status"`
	// @ What the admins wrote about it, in plain text.
	Note string `json:"note"`
	// @ Who set the status last. Null while nobody has.
	HandledBy *uuid.UUID `json:"handled_by"`
	HandledAt *time.Time `json:"handled_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// ReportList is one page, newest first. NextCursor is nil on the last.
// @ One page of reports.
type ReportList struct {
	Items []Report `json:"items"`
	// @ Pass it as `cursor` to get the next page; null on the last one.
	NextCursor *uuid.UUID `json:"next_cursor"`
}

// @ Request body for handling a report.
type HandleReportInput struct {
	ReportID uuid.UUID           `json:"-"`
	Status   ReportStatus        `json:"status"        validate:"required,oneof=open reviewing resolved dismissed"`
	Note     patch.Field[string] `json:"note,omitzero" validate:"omitempty,max=4000"`
}

// @ Request body for a report. One of `project_id` and `website` is required.
type ReportProjectInput struct {
	// @ The project's id, as its public page has it.
	ProjectID *uuid.UUID `json:"project_id"`
	// @ A website or a page of it. Only its host is kept.
	Website *string      `json:"website" validate:"omitempty,max=2048"                                                             example:"https://shop.example.com"`
	Reason  ReportReason `json:"reason"  validate:"required,oneof=targets_minors scam illegal_content privacy impersonation other" example:"scam"`
	// @ What happened, in plain text.
	Details *string `json:"details" validate:"omitempty,max=4000" example:"They took my payment and never answered."`
	// @ Where IdentityX may ask for more. Only its admins see it.
	ContactEmail *types.Email `json:"contact_email"`
	// @ The token of the Cloudflare Turnstile widget.
	BotCheckToken *string `json:"bot_check_token" validate:"omitempty,max=2048"`
}

type ListReportsInput struct {
	Status    *ReportStatus
	Reason    *ReportReason
	ProjectID *uuid.UUID
	Cursor    *uuid.UUID
	Limit     *int
}

// The in-app notifications of moderation. A project's owner gets the first
// three, IdentityX's admins the last.
const (
	NotificationProjectBanned   = "project_banned"
	NotificationProjectUnbanned = "project_unbanned"
	NotificationProjectWarned   = "project_warning"
	NotificationProjectReported = "project_report"
)

// PersonHashLabel is whose hashes a ban keeps of a person (crypto.NewHasher). It
// never changes: the stored ones would match nobody.
const PersonHashLabel = "identityx/keyedhash/v1"
