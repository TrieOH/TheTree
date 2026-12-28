package models

import (
	"time"
	"uuid"
)

type FormStatus string

const (
	FormStatusDraft    FormStatus = "draft"
	FormStatusOpen     FormStatus = "open"
	FormStatusClosed   FormStatus = "closed"
	FormStatusArchived FormStatus = "archived"
)

// @ A form.
type Form struct {
	ID          uuid.UUID  `json:"id"`
	NamespaceID *uuid.UUID `json:"namespace_id"`
	OwnerID     uuid.UUID  `json:"owner_id"     validate:"required"`
	CreatedBy   uuid.UUID  `json:"created_by"   validate:"required"`
	Title       string     `db:"name"           json:"title"        validate:"required,max=255"`
	Status      FormStatus `json:"status"`
	OpenedAt    *time.Time `json:"opened_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type FormMemberRole string

const (
	FormMemberRoleMember FormMemberRole = "member"
	FormMemberRoleAdmin  FormMemberRole = "admin"
	FormMemberRoleOwner  FormMemberRole = "owner"
)

func (r FormMemberRole) Rank() int {
	switch r {
	case FormMemberRoleMember:
		return 0
	case FormMemberRoleAdmin:
		return 1
	case FormMemberRoleOwner:
		return 2
	default:
		return 0
	}
}

func (r FormMemberRole) String() string { return string(r) }

// @ Membership of a user in a form.
type FormMember struct {
	UserID  uuid.UUID      `json:"user_id"`
	FormID  uuid.UUID      `json:"form_id"`
	Role    FormMemberRole `json:"role"`
	AddedAt time.Time      `json:"added_at"`
	AddedBy uuid.UUID      `json:"added_by"`
}

// @ Request body for adding a form member.
type AddFormMemberInput struct {
	UserID uuid.UUID      `json:"user_id" validate:"required"                          example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	FormID uuid.UUID      `json:"-"`
	Role   FormMemberRole `json:"role"    validate:"required,oneof=member admin owner" example:"admin"`
}

// @ Request body for removing a form member.
type RemoveFormMemberInput struct {
	UserID uuid.UUID `json:"user_id" validate:"required" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	FormID uuid.UUID `json:"-"`
}

// @ A form with its full structure (steps, fields, answers).
type FullForm struct {
	Form `json:"form"`

	Steps []FullStep `json:"steps"`
}

// @ A form with its steps and fields (no answers) — the public answer view.
type FormAnswerable struct {
	Form `json:"form"`

	Steps []StepAnswerable `json:"steps"`
}

// @ A step with its fields and answers.
type FullStep struct {
	Step `json:"step"`

	Fields []FullField `json:"fields"`
}

// @ A step with its fields, without answers.
type StepAnswerable struct {
	Step `json:"step"`

	Fields []FieldAnswerable `json:"fields"`
}

// @ A field with its select configuration, without answers.
type FieldAnswerable struct {
	Field              `json:"field"`
	*FieldSelectConfig `json:"field_select_config,omitempty"`
}

// @ A field with its answers.
type FullField struct {
	Field `json:"field"`

	Answers []FullAnswer `json:"answers"`
}

// @ An answer with the responder's email.
type FullAnswer struct {
	Answer `json:"answer"`

	// @ Responder email.
	Responder string `json:"responder"`
}
