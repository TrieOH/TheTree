package models

import (
	"github.com/TrieOH/ts/kit/types"
)

// @ The body of an erasure: one person who answered.
type ErasePersonInput struct {
	// @ How your forms know them: your app's own ID for them, with `app_user`,
	// @ their Informd account's, with `account`, or their proven address, with
	// @ `email`. An address someone only typed in a form isn't looked at.
	Kind ErasableKind `json:"kind" validate:"required,oneof=app_user account email" example:"app_user"`
	ID   string       `json:"id"   validate:"required,max=254"                      example:"user-42"`
}

type ErasableKind string

const (
	ErasableAppUser ErasableKind = "app_user"
	ErasableAccount ErasableKind = "account"
	ErasableEmail   ErasableKind = "email"
)

// Email is the address, false when it isn't one.
func (in *ErasePersonInput) Email() (string, bool) {
	address, ok := types.ParseEmail(in.ID)
	return string(address), ok
}

// @ What was erased.
type Erasure struct {
	Responses int `json:"responses"`
	// @ Answers they saved and never sent.
	Unfinished int `json:"unfinished"`
}

// RespondentName is how a form knows a respondent.
type RespondentName struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}
