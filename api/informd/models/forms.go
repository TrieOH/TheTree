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
	ID uuid.UUID `json:"id"`
	// @ The namespace it's in. Null when it belongs to a person.
	NamespaceID *uuid.UUID `json:"namespace_id"`
	// @ The group it's in, one of the namespace's.
	GroupID *uuid.UUID `json:"group_id"`
	// @ The person it belongs to. Null when it's in a namespace.
	OwnerID   *uuid.UUID `json:"owner_id"`
	CreatedBy uuid.UUID  `json:"created_by"`
	Title     string     `db:"name"         json:"title" validate:"required,max=255"`
	Status    FormStatus `json:"status"`
	// @ The version people answer. Null until the first is published.
	Version *int `json:"version"`
	// @ Goes up with every save of the draft.
	DraftRevision int          `json:"draft_revision"`
	Settings      FormSettings `json:"settings"`
	Tags          []Tag        `db:",optional"        json:"tags"`
	OpenedAt      *time.Time   `json:"opened_at"`
	ClosedAt      *time.Time   `json:"closed_at"`
	ArchivedAt    *time.Time   `json:"archived_at"`
	// @ When Informd\'s staff blocked it, so nobody can answer. Null if they
	// @ didn\'t.
	BlockedAt     *time.Time `json:"blocked_at"`
	BlockedReason *string    `json:"blocked_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	// @ When it was deleted. Null if it wasn't.
	DeletedAt *time.Time `json:"deleted_at"`
}

// @ The body of createForm.
type CreateFormInput struct {
	Title string `json:"title" validate:"required,max=255" example:"Registration form"`
	// @ The namespace to create it in. Left out, the form is yours.
	NamespaceID *uuid.UUID `json:"namespace_id"`
	// @ The group to create it in. Its namespace can be left out.
	GroupID *uuid.UUID `json:"group_id"`
}

// @ The body of moveForm: one of them.
type MoveFormInput struct {
	// @ The namespace to move it to, outside of any group.
	NamespaceID *uuid.UUID `json:"namespace_id"`
	// @ The group to move it to.
	GroupID *uuid.UUID `json:"group_id"`
}

// @ The body of renameForm.
type RenameFormInput struct {
	Title string `json:"title" validate:"required,max=255" example:"Registration form"`
}

// @ The body of duplicateForm.
type DuplicateFormInput struct {
	// @ What to call the copy. Left out, the same.
	Title *string `json:"title" validate:"omitempty,min=1,max=255"`
}

// @ The body of duplicateGroupForms.
type DuplicateFormsInput struct {
	// @ Copy the forms with this tag.
	FromTagID uuid.UUID `json:"from_tag_id" validate:"required"`
	// @ The tag the copies get in its place. Their other tags stay.
	To TagRef `json:"to"`
}

// FormFilter says whose forms to list: a group's, a namespace's, or, with
// neither, the caller's own.
type FormFilter struct {
	// TagID is a tag, and ExternalTagID the app's own ID for one.
	TagID         *uuid.UUID
	ExternalTagID *string
	NamespaceID   *uuid.UUID
	GroupID       *uuid.UUID
}
