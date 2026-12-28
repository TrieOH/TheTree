package models

import (
	"time"
	"uuid"
)

// @ Answers someone saved to finish later. Nobody who manages the form sees
// @ them. They are deleted after 30 days without a change.
type Unfinished struct {
	ID     uuid.UUID `json:"-"`
	FormID uuid.UUID `json:"form_id"`
	// @ The version they started. They can finish it, even after a newer one.
	Version int     `json:"version"`
	Person  *string `json:"-"`
	Answers Answers `json:"answers"`
	// @ Where they stopped.
	PageID  *uuid.UUID `json:"page_id"`
	SavedAt time.Time  `json:"saved_at"`
}

// @ Saved answers, with what is needed to go on.
type UnfinishedForm struct {
	Unfinished
	// @ What that version asks.
	Definition

	// @ What finds it again: send it as `X-Unfinished-Token`. Someone who is
	// @ signed in or has their own private link doesn't need it.
	Token string `json:"token"`
}

// @ The body of saveUnfinished.
type SaveUnfinishedInput struct {
	// @ The version that is being answered. Left out, it's the current one.
	Version *int `json:"version"`
	// @ As they are. Only what is sent in the end has to be right.
	Answers Answers `json:"answers" validate:"required"`
	// @ The page the person is on.
	PageID *uuid.UUID `json:"page_id"`
}
