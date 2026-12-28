package models

import "uuid"

// @ Who answered. Null when nobody knows, or when the form is anonymous.
type Respondent struct {
	// @ `account` is an Informd account, `invited` someone with a private link of
	// @ their own, and `app_user` someone an app knows.
	Kind RespondentKind `json:"kind"`
	// @ The account's ID, the link's, or the app's own ID for them.
	ID string `json:"id"`
	// @ Their address, when it was proven to be theirs. For an `app_user`, what
	// @ the app said.
	Email *string `json:"email"`
	// @ Only for an `app_user`, when the app said it.
	Name *string `json:"name"`
}

type RespondentKind string

const (
	RespondentAccount RespondentKind = "account"
	RespondentInvited RespondentKind = "invited"
	RespondentAppUser RespondentKind = "app_user"
)

// Key tells the people of a form apart, whatever key their app used.
func (r *Respondent) Key(formID uuid.UUID) string {
	return formID.String() + "|" + string(r.Kind) + "|" + r.ID
}
