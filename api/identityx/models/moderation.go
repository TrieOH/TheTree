package models

import (
	"time"
	"uuid"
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
type Ban struct {
	ID          uuid.UUID  `json:"id"`
	Kind        BanKind    `json:"kind"`
	ProjectID   *uuid.UUID `json:"project_id"`
	ProjectName *string    `json:"project_name"`
	ActorID     *uuid.UUID `json:"actor_id"`
	// Email is nil once the account is deleted.
	Email  *string `json:"email"`
	Reason string  `json:"reason"`
	// BannedBy is nil for a reader who may not know.
	BannedBy *uuid.UUID `json:"banned_by"`
	BannedAt time.Time  `json:"banned_at"`
}

// NewBan is a Ban to store.
type NewBan struct {
	Kind      BanKind
	ProjectID *uuid.UUID
	ActorID   *uuid.UUID
	Reason    string
	BannedBy  uuid.UUID
}

// PersonBan is a ban as the person it keeps out is told about it.
type PersonBan struct {
	Reason string
	// SupportEmail is their project's, nil when it has none.
	SupportEmail *string
}

// SessionBlock is what keeps an account from starting a session. Both are
// empty when nothing does.
type SessionBlock struct {
	Ban            *PersonBan
	ProjectBlocked bool
}

type ProjectWarning struct {
	ID        uuid.UUID  `json:"id"`
	ProjectID uuid.UUID  `json:"project_id"`
	Reason    string     `json:"reason"`
	Deadline  *time.Time `json:"deadline"`
	// WarnedBy is nil for a reader who may not know.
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
type Report struct {
	ID uuid.UUID `json:"id"`
	// ProjectID is the project named, which may not exist, or the one the
	// website belongs to.
	ProjectID    *uuid.UUID   `json:"project_id"`
	ProjectName  *string      `json:"project_name"`
	Website      *string      `json:"website"`
	Reason       ReportReason `json:"reason"`
	Details      string       `json:"details"`
	ContactEmail *string      `json:"contact_email"`
	Status       ReportStatus `json:"status"`
	Note         string       `json:"note"`
	HandledBy    *uuid.UUID   `json:"handled_by"`
	HandledAt    *time.Time   `json:"handled_at"`
	CreatedAt    time.Time    `json:"created_at"`
}

// ReportList is one page, newest first. NextCursor is nil on the last.
type ReportList struct {
	Items      []Report   `json:"items"`
	NextCursor *uuid.UUID `json:"next_cursor"`
}

type ReportProjectInput struct {
	ProjectID     *uuid.UUID
	Website       *string
	Reason        ReportReason
	Details       *string
	ContactEmail  *string
	BotCheckToken *string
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
