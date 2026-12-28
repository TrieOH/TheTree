package models

import (
	"time"
	"uuid"
)

// What jobs are queued with. Their JSON is in the queue, so a field keeps its
// name.

// AuthEmail is the background job payload for an async verify/reset
// email. The token is minted and persisted in the request path (retry-safe:
// a retry reuses the same token instead of minting a second one);
// the worker only resolves the template, renders, and sends.
type AuthEmail struct {
	TemplateKind string     `json:"kind"`
	Token        string     `json:"token"`
	ToEmail      string     `json:"to_email"`
	ProjectID    *uuid.UUID `json:"project_id,omitempty"`
	ProjectName  string     `json:"project_name,omitempty"`
	BaseDomain   string     `json:"base_domain"`
	Expiry       int        `json:"expiry"`
}

// EmailChangeTarget distinguishes the two independent confirmation emails sent
// during a dual-confirmation email change.
type EmailChangeTarget string

const (
	EmailChangeTargetOld EmailChangeTarget = "old"
	EmailChangeTargetNew EmailChangeTarget = "new"
)

// EmailChangeEmail is the background job payload for one half of a
// dual-confirmation email change. Two jobs are enqueued per request: one to
// the current address (target="old") and one to the new address (target="new").
type EmailChangeEmail struct {
	Target      EmailChangeTarget `json:"target"`
	ToEmail     string            `json:"to_email"`
	OldEmail    string            `json:"old_email"`
	NewEmail    string            `json:"new_email"`
	Token       string            `json:"token"`
	BaseDomain  string            `json:"base_domain"`
	AppName     string            `json:"app_name"`
	ExpiryHours int               `json:"expiry_hours"`
}

// ModerationNotice is what an email about a ban or a warning tells.
type ModerationNotice string

const (
	AccountBanned   ModerationNotice = "account_banned"
	AccountUnbanned ModerationNotice = "account_unbanned"
	ProjectBanned   ModerationNotice = "project_banned"
	ProjectUnbanned ModerationNotice = "project_unbanned"
	ProjectWarned   ModerationNotice = "project_warned"
)

// ModerationEmail is the background job payload of an email about a
// ban or a warning. It has all the email says, so the account may be gone by
// the time it's sent.
type ModerationEmail struct {
	Notice  ModerationNotice `json:"notice"`
	ToEmail string           `json:"to_email"`
	// Scope names the project, or the platform.
	Scope string `json:"scope"`
	// Platform is set when an account of the platform itself was banned.
	Platform     bool       `json:"platform"`
	Reason       string     `json:"reason"`
	Deadline     *time.Time `json:"deadline"`
	ContactEmail string     `json:"contact_email"`
	AppName      string     `json:"app_name"`
}

// VerificationEmail is the background job payload of an email that
// tells a project's owner about its verification or its limit.
type VerificationEmail struct {
	Notice  VerificationNotice `json:"notice"`
	ToEmail string             `json:"to_email"`
	Project string             `json:"project"`
	// Missing is what the project still needs to be verified.
	Missing []ProjectRequirement `json:"missing"`
	// GraceEndsAt is nil when the limit applies already.
	GraceEndsAt *time.Time `json:"grace_ends_at"`
	// Users is how many people the project has, up to the limit.
	Users   int    `json:"users"`
	AppName string `json:"app_name"`
}

// SupportEmailConfirmation is the background job payload of the email
// with the link that confirms a project's support email.
type SupportEmailConfirmation struct {
	ToEmail     string `json:"to_email"`
	Project     string `json:"project"`
	Token       string `json:"token"`
	BaseURL     string `json:"base_url"`
	ExpiryHours int    `json:"expiry_hours"`
	AppName     string `json:"app_name"`
}

// InvitationEmail is the background job payload for sending an
// organization or project membership invitation email. Platform-only:
// invitation links always point at APP_URL/invite?token=<rawToken>.
type InvitationEmail struct {
	TargetKind    InvitationTargetKind `json:"target_kind"`
	TargetName    string               `json:"target_name"`
	Role          InvitationRole       `json:"role"`
	ToEmail       string               `json:"to_email"`
	Token         string               `json:"token"`
	InviterHandle string               `json:"inviter_handle,omitempty"`
	AppURL        string               `json:"app_url"`
	AppName       string               `json:"app_name"`
	ExpiryDays    int                  `json:"expiry_days"`
}

// LegalNoticeJob is the job that sends a notice's emails. The recipients are
// rows written with the version, so the job may be lost, late or repeated:
// it only sends what is still missing.
type LegalNoticeJob struct {
	DocumentID uuid.UUID          `json:"document_id"`
	Purpose    LegalNoticePurpose `json:"purpose"`
}

// LegalTestEmail is the job that sends one person what a document's
// notice will look like. It names the draft: a queue message is too small
// for its text. A nil project is the platform's embedded document.
type LegalTestEmail struct {
	ActorID   uuid.UUID         `json:"actor_id"`
	ProjectID *uuid.UUID        `json:"project_id,omitempty"`
	Document  LegalDocumentKind `json:"document"`
}
