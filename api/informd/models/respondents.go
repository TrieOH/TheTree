package models

import "uuid"

// @ Who answered. Null when nobody knows, or when the form is anonymous.
type Respondent struct {
	// @ `account` is an Informd account.
	Kind RespondentKind `json:"kind"`
	// @ The account's ID.
	ID string `json:"id"`
	// @ Their address, when it was proven to be theirs.
	Email *string `json:"email"`
}

type RespondentKind string

const RespondentAccount RespondentKind = "account"

// Key tells people of a form apart: two apps can each have a user 1.
func (r *Respondent) Key(formID uuid.UUID) string {
	return formID.String() + "|" + string(r.Kind) + "|" + r.ID
}
