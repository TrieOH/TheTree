package informd

import (
	"encoding/json"
	"time"
	"uuid"
)

// Where forms live, with their own people. It belongs to a person or to an
// organization.
type Namespace struct {
	ID uuid.UUID `json:"id"`
	// The person it belongs to. Null when it's an organization's.
	OwnerID *uuid.UUID `json:"owner_id"`
	// The organization it belongs to. Null when it's a person's.
	OrganizationID *uuid.UUID `json:"organization_id"`
	// Your app's own ID for it. No two of the same owner share one.
	ExternalID *string   `json:"external_id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// A part of a namespace with its own forms, like one event of a university.
type Group struct {
	ID          uuid.UUID `json:"id"`
	NamespaceID uuid.UUID `json:"namespace_id"`
	// Your app's own ID for it. No two groups of a namespace share one.
	ExternalID *string `json:"external_id"`
	// Names can repeat.
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type FormStatus string

const (
	FormStatusDraft    FormStatus = "draft"
	FormStatusOpen     FormStatus = "open"
	FormStatusClosed   FormStatus = "closed"
	FormStatusArchived FormStatus = "archived"
)

// A form.
type Form struct {
	ID uuid.UUID `json:"id"`
	// The namespace it's in. Null when it belongs to a person.
	NamespaceID *uuid.UUID `json:"namespace_id"`
	// The group it's in, one of the namespace's.
	GroupID *uuid.UUID `json:"group_id"`
	// The person it belongs to. Null when it's in a namespace.
	OwnerID   *uuid.UUID `json:"owner_id"`
	CreatedBy uuid.UUID  `json:"created_by"`
	Title     string     `json:"title"`
	Status    FormStatus `json:"status"`
	// The version people answer. Null until the first is published.
	Version *int `json:"version"`
	// Goes up with every save of the draft.
	DraftRevision int          `json:"draft_revision"`
	Settings      FormSettings `json:"settings"`
	Tags          []Tag        `json:"tags"`
	OpenedAt      *time.Time   `json:"opened_at"`
	ClosedAt      *time.Time   `json:"closed_at"`
	ArchivedAt    *time.Time   `json:"archived_at"`
	// When Informd's staff blocked it, so nobody can answer. Null if they
	// didn't.
	BlockedAt     *time.Time `json:"blocked_at"`
	BlockedReason *string    `json:"blocked_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// How a form is answered. It isn't part of a version: a change counts at
// once.
type FormSettings struct {
	// Who may answer. `anyone` proves nothing about who they are.
	// `signed_in` needs an Informd account, and `invited` one of the form's
	// private links. With `app`, only an app with an app key can let people
	// answer, with a form session for each.
	Audience Audience `json:"audience"`
	// If each person answers only once. Not for `anyone`, because nothing
	// tells them apart. A link that isn't for one person can be used by many.
	Once bool `json:"once"`
	// If nobody is told who answered. It can't change once there are
	// responses.
	Anonymous bool `json:"anonymous"`
	// If people can change their answers after sending them, while the form
	// is open.
	Editable bool `json:"editable"`
	// When an open form starts taking answers. Null for at once.
	OpensAt *time.Time `json:"opens_at"`
	// When it stops. Null for never.
	ClosesAt *time.Time `json:"closes_at"`
	// How many responses it takes. Null for any number.
	MaxResponses *int `json:"max_responses"`
	// What people read after sending. Null for the usual message.
	ThanksMessage *string `json:"thanks_message"`
	// Where they can go next.
	ThanksURL *string `json:"thanks_url"`
	// If whoever answers gets a copy by email. Only to an address that is
	// proven to be theirs: their account's, or the one of their private
	// link.
	EmailCopy bool `json:"email_copy"`
}

type Audience string

const (
	AudienceAnyone   Audience = "anyone"
	AudienceSignedIn Audience = "signed_in"
	AudienceInvited  Audience = "invited"
	AudienceApp      Audience = "app"
)

// A label to filter by. It belongs to a group, a namespace or a person, and
// gives no access to anything.
type Tag struct {
	ID          uuid.UUID  `json:"id"`
	OwnerID     *uuid.UUID `json:"owner_id"`
	NamespaceID *uuid.UUID `json:"namespace_id"`
	GroupID     *uuid.UUID `json:"group_id"`
	// Your app's own ID for it. The name can change, and this doesn't.
	ExternalID *string   `json:"external_id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
}

// A tag to put on something. It's made if it isn't there yet.
type TagRef struct {
	// Your app's own ID for it. With it, a new name renames the tag.
	ExternalID *string `json:"external_id"`
	// Needed without an `external_id`.
	Name string `json:"name"`
}

// Answers are what someone answered, by the question's ID.
type Answers map[uuid.UUID]json.RawMessage

// Who answered. Null when nobody knows, or when the form is anonymous.
type Respondent struct {
	// `account` is an Informd account, `invited` someone with a private link of
	// their own, and `app_user` someone an app knows.
	Kind RespondentKind `json:"kind"`
	// The account's ID, the link's, or the app's own ID for them.
	ID string `json:"id"`
	// Their address, when it was proven to be theirs. For an `app_user`, what
	// the app said.
	Email *string `json:"email"`
	// Only for an `app_user`, when the app said it.
	Name *string `json:"name"`
}

type RespondentKind string

const (
	RespondentAccount RespondentKind = "account"
	RespondentInvited RespondentKind = "invited"
	RespondentAppUser RespondentKind = "app_user"
)

// One person's answers to a form.
type Response struct {
	ID     uuid.UUID `json:"id"`
	FormID uuid.UUID `json:"form_id"`
	// The version of the form they answered.
	Version    int         `json:"version"`
	Respondent *Respondent `json:"respondent"`
	// What they typed. Nothing proves it's theirs.
	Email *string `json:"email"`
	// By the question's ID.
	Answers Answers `json:"answers"`
	// What came with the link, by the hidden field's key.
	Hidden map[string]string `json:"hidden"`
	// Only the day, when the form is anonymous.
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	// When whoever answered last changed it. Null if they never did.
	EditedAt *time.Time `json:"edited_at"`
	// When one of the form's people last changed it. Null if nobody did.
	CorrectedAt *time.Time `json:"corrected_at"`
}

// A response, as the form's people see it.
type ReceivedResponse struct {
	Response

	// Whoever answered doesn't see them.
	Tags []Tag `json:"tags"`
}

// What a response said before one of the form's people changed it.
type Correction struct {
	ID         uuid.UUID `json:"id"`
	ResponseID uuid.UUID `json:"response_id"`
	// The account or the app key that changed it.
	CorrectedBy uuid.UUID `json:"corrected_by"`
	// All the answers, as they were.
	Before    Answers   `json:"before"`
	CreatedAt time.Time `json:"created_at"`
}

// A response with all that is needed to show it.
type ResponseInFull struct {
	ReceivedResponse

	// What the version they answered asks.
	Asked Definition `json:"asked"`
	// The files in its answers.
	Files []File `json:"files"`
}

// A file someone answered with.
type File struct {
	ID          uuid.UUID  `json:"id"`
	FormID      *uuid.UUID `json:"form_id"`
	QuestionID  uuid.UUID  `json:"question_id"`
	ResponseID  *uuid.UUID `json:"response_id"`
	Name        string     `json:"name"`
	ContentType string     `json:"content_type"`
	// In bytes.
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// Where to read a file, for a short time. Whoever has the address can, so
// don't pass it on.
type FileDownload struct {
	File

	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// A form's responses put together.
type FormResults struct {
	Responses int `json:"responses"`
	// When the first and the last of them were sent.
	FirstAt *time.Time `json:"first_at"`
	LastAt  *time.Time `json:"last_at"`
	// How many were sent each day, in UTC. Days without any are left out.
	Days []DayCount `json:"days"`
	// As the newest version has them, and then the ones only older versions
	// had.
	Questions []QuestionResults `json:"questions"`
}

type DayCount struct {
	Day       string `json:"day"`
	Responses int    `json:"responses"`
}

// All the answers to one question.
type QuestionResults struct {
	ID    uuid.UUID    `json:"id"`
	Key   string       `json:"key"`
	Title string       `json:"title"`
	Type  QuestionType `json:"type"`
	// If the newest version doesn't ask it any more.
	Removed bool `json:"removed"`
	// How many responses answered it.
	Answered int `json:"answered"`
	// How often each answer was given. Only for selects, yes or no, ratings
	// and scales, with the ones nobody chose too.
	Choices []ChoiceCount `json:"choices"`
	// How many wrote an option of their own.
	Others int `json:"others"`
	// Only for numbers, ratings and scales, once someone answered.
	Numbers *NumberResults `json:"numbers"`
	// The newest texts, up to 10, also the options people wrote themselves.
	Latest []string `json:"latest"`
}

type ChoiceCount struct {
	// What the answer holds, like an option's ID.
	Answer    string `json:"answer"`
	Label     string `json:"label"`
	Responses int    `json:"responses"`
}

type NumberResults struct {
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Average float64 `json:"average"`
}

// One person of an app, answering one form. The app's server starts it, and
// gives its token to whoever answers. It's good for one response.
type FormSession struct {
	ID     uuid.UUID `json:"id"`
	FormID uuid.UUID `json:"form_id"`
	// The version it was made for, which is the one they see.
	Version int       `json:"version"`
	KeyID   uuid.UUID `json:"key_id"`
	// Null when the app didn't say who it is.
	User *AppUser `json:"user"`
	// What is answered to begin with, by the question's ID.
	Answers Answers `json:"answers"`
	// The questions whose answer can't be changed.
	Locked []uuid.UUID `json:"locked"`
	// By the hidden field's key.
	Hidden map[string]string `json:"hidden"`
	// The tags the response gets.
	Tags      []TagRef  `json:"tags"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	// When the form was sent. Null if it wasn't yet, and only the day for an
	// anonymous form.
	UsedAt *time.Time `json:"used_at"`
	// The response it made. Always null for an anonymous form.
	ResponseID *uuid.UUID `json:"response_id"`
	// What proves it. Send it as `X-Form-Session` when answering. Whoever has
	// it can answer as that person.
	Token string `json:"token"`
	// Informd's page for it, with the token in it. Send the person there, or
	// use the token in your own design.
	URL string `json:"url"`
	// Where that page sends them back to.
	ReturnURL *string `json:"return_url"`
}

// Someone who uses an app, as the app knows them. Informd takes its word.
type AppUser struct {
	// Your app's own ID for them. "Once per person" goes by it, so it can't
	// change.
	ID    string  `json:"id"`
	Email *string `json:"email"`
	Name  *string `json:"name"`
}

// A private link to answer a form.
type FormLink struct {
	ID     uuid.UUID `json:"id"`
	FormID uuid.UUID `json:"form_id"`
	// Whose it is. Null for a link anybody who has it can use.
	Email *string `json:"email"`
	// Null when it never expires.
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedBy uuid.UUID  `json:"created_by"`
	// If it was sent by email.
	Emailed   bool      `json:"emailed"`
	CreatedAt time.Time `json:"created_at"`
	// What proves it. Send it as `X-Form-Link` when answering in your own
	// design. Whoever has it can answer as that person.
	Token string `json:"token"`
	// The form's page, with the token in it.
	URL string `json:"url"`
}
