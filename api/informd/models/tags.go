package models

import (
	"time"
	"uuid"
)

// @ A label to filter by. It belongs to a group, a namespace or a person, and
// @ gives no access to anything.
type Tag struct {
	ID          uuid.UUID  `json:"id"`
	OwnerID     *uuid.UUID `json:"owner_id"`
	NamespaceID *uuid.UUID `json:"namespace_id"`
	GroupID     *uuid.UUID `json:"group_id"`
	// @ Your app's own ID for it. The name can change, and this doesn't.
	ExternalID *string   `json:"external_id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
}

// TagOfForm is a tag, and a form that has it.
type TagOfForm struct {
	Tag

	FormID uuid.UUID `json:"form_id"`
}

// TagOfResponse is a tag, and a response that has it.
type TagOfResponse struct {
	Tag

	ResponseID uuid.UUID `json:"response_id"`
}

// @ A tag to put on something. It's made if it isn't there yet.
type TagRef struct {
	// @ Your app's own ID for it. With it, a new name renames the tag.
	ExternalID *string `json:"external_id" validate:"omitempty,min=1,max=200" example:"edition-2026"`
	// @ Needed without an `external_id`.
	Name string `json:"name" validate:"required_without=ExternalID,max=100" example:"2026"`
}

// @ The body of setFormTags: all the tags the form should have.
type SetFormTagsInput struct {
	Tags []TagRef `json:"tags" validate:"max=20,dive"`
}

// @ The body of setResponseTags: all the tags the response should have.
type SetResponseTagsInput struct {
	Tags []TagRef `json:"tags" validate:"max=20,dive"`
}

// @ The body of renameTag.
type RenameTagInput struct {
	Name string `json:"name" validate:"required,max=100" example:"2026"`
}
