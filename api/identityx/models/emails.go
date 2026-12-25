package models

import (
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

// @ The kind of auth email. `verify`, `reset`, and the ToS-change notice `tos`.
type EmailTemplateKind string

const (
	VerifyEmailTemplateKind EmailTemplateKind = "verify"
	ResetEmailTemplateKind  EmailTemplateKind = "reset"
	TosEmailTemplateKind    EmailTemplateKind = "tos"
)

// Valid reports whether e is one of EmailTemplateKind's values: request validation
// refuses any other before the operation runs.
func (e EmailTemplateKind) Valid() bool {
	switch e {
	case VerifyEmailTemplateKind, ResetEmailTemplateKind, TosEmailTemplateKind:
		return true
	}
	return false
}

// Values are EmailTemplateKind's values, in the spec's order.
func (EmailTemplateKind) Values() []string { return []string{"verify", "reset", "tos"} }

// AllEmailTemplateKinds is the set of template kinds a project can
// override. The effective template for a project is its override (if any)
// or the baked-in default.
var AllEmailTemplateKinds = []EmailTemplateKind{VerifyEmailTemplateKind, ResetEmailTemplateKind, TosEmailTemplateKind}

type EmailTemplate struct {
	ID        uuid.UUID         `json:"id"`
	ProjectID uuid.UUID         `json:"project_id"`
	Kind      EmailTemplateKind `json:"kind"`
	Subject   string            `json:"subject"`
	Body      string            `json:"body"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// EffectiveEmailTemplate is a template as served to clients: the project
// override when one exists, otherwise the built-in default, with Source
// telling the caller which one it is.
// @ The effective template for one kind, as served by the email
// @ template endpoints.
type EffectiveEmailTemplate struct {
	Kind EmailTemplateKind `json:"kind"`
	// @ Effective subject (override or default).
	Subject string `json:"subject"`
	// @ Effective body (override or default).
	Body string `json:"body"`
	// @ Whether this is the project's override or the built-in default.
	Source string `json:"source" validate:"oneof=default override"` // "default" | "override"
}

type ActionTokenPurpose string

const (
	EmailVerifyActionTokenPurpose   ActionTokenPurpose = "email_verify"
	PasswordResetActionTokenPurpose ActionTokenPurpose = "password_reset"
	// SupportEmailConfirmActionTokenPurpose is the link that confirms a
	// project's support email. Its token names the project and the address.
	SupportEmailConfirmActionTokenPurpose ActionTokenPurpose = "support_email_confirm"
	// DataAccessActionTokenPurpose is the token a closed project's account
	// takes its data and leaves with (internal/sessiongate). It's never
	// stored: it works more than once until it expires.
	DataAccessActionTokenPurpose ActionTokenPurpose = "data_access"
)

type ActionToken struct {
	JTI       uuid.UUID          `json:"jti"`
	Purpose   ActionTokenPurpose `json:"purpose"`
	ActorID   uuid.UUID          `json:"actor_id"`
	ExpiresAt time.Time          `json:"expires_at"`
	UsedAt    *time.Time         `json:"used_at"`
	CreatedAt time.Time          `json:"created_at"`
}

// ActionTokenClaims is the JWT carried by verify/reset links. Subject is
// the actor ID, ID the jti (both uuid strings); Purpose scopes the token to
// exactly one flow; ProjectID distinguishes project actors from platform
// actors (it also travels on the URL for the SPA, but the claim is the
// source of truth at redemption).
type ActionTokenClaims struct {
	jwt.RegisteredClaims

	Purpose   string     `json:"purpose"`
	ProjectID *uuid.UUID `json:"project_id,omitempty"`
	// Email is the address a support_email_confirm token was sent to.
	Email string `json:"email,omitempty"`
}
