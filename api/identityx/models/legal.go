package models

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"
)

// Brasilia is where the days of legal documents start. Brazil has had no
// daylight saving time since 2019.
var Brasilia = time.FixedZone("BRT", -3*60*60)

// LegalDocumentKind is a document people accept. Each kind has its own
// versions, for the platform and for each project.
// @ `terms` is the terms of service. `project_agreement` is the
// @ platform's agreement with whoever owns a project; a project has no
// @ such document, and nobody accepts it to sign up. Each document has its
// @ own versions.
type LegalDocumentKind string

const (
	LegalTerms         LegalDocumentKind = "terms"
	LegalPrivacyPolicy LegalDocumentKind = "privacy_policy"
	// LegalProjectAgreement is the platform's agreement with whoever owns a
	// project (ADR-0032). Only the platform has one.
	LegalProjectAgreement LegalDocumentKind = "project_agreement"
)

// UserLegalDocuments are the kinds every human accepts in their scope.
var UserLegalDocuments = []LegalDocumentKind{LegalTerms, LegalPrivacyPolicy}

// PlatformLegalDocuments are the kinds the platform publishes.
var PlatformLegalDocuments = append(slices.Clone(UserLegalDocuments), LegalProjectAgreement)

// Name is the kind as a person reads it.
func (k LegalDocumentKind) Name() string {
	switch k {
	case LegalPrivacyPolicy:
		return "Privacy Policy"
	case LegalProjectAgreement:
		return "Project Agreement"
	case LegalTerms:
	}
	return "Terms of Service"
}

// LegalChange says what a version asks of people: a major needs accepting
// again, a revision is covered by any acceptance of its major.
// @ A `major` needs accepting again; a `revision` doesn't.
type LegalChange string

const (
	LegalMajor    LegalChange = "major"
	LegalRevision LegalChange = "revision"
)

// LegalVersion is a document's version, written major.revision ("2.1").
// @type string
type LegalVersion struct {
	Major    int
	Revision int
}

var errLegalVersion = errors.New("a version is major.revision, like 2.1")

// ParseLegalVersion reads "2.1". It accepts only what String writes.
func ParseLegalVersion(s string) (LegalVersion, error) {
	major, revision, _ := strings.Cut(s, ".")
	m, err1 := strconv.ParseInt(major, 10, 32)
	r, err2 := strconv.ParseInt(revision, 10, 32)
	v := LegalVersion{Major: int(m), Revision: int(r)}
	if err1 != nil || err2 != nil || m < 1 || r < 0 || v.String() != s {
		return LegalVersion{}, fmt.Errorf("%w: %q", errLegalVersion, s)
	}
	return v, nil
}

func (v LegalVersion) String() string {
	return strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Revision)
}

// MarshalText writes the version as String does, in JSON too.
func (v LegalVersion) MarshalText() ([]byte, error) { return []byte(v.String()), nil }

// UnmarshalText reads what MarshalText wrote.
func (v *LegalVersion) UnmarshalText(text []byte) error {
	parsed, err := ParseLegalVersion(string(text))
	if err != nil {
		return err
	}
	*v = parsed
	return nil
}

// Compare is negative when v comes before other.
func (v LegalVersion) Compare(other LegalVersion) int {
	return cmp.Or(cmp.Compare(v.Major, other.Major), cmp.Compare(v.Revision, other.Revision))
}

// Next is the version a change makes. The zero version's next major is 1.0.
func (v LegalVersion) Next(change LegalChange) LegalVersion {
	if change == LegalMajor {
		return LegalVersion{Major: v.Major + 1}
	}
	return LegalVersion{Major: v.Major, Revision: v.Revision + 1}
}

// LegalDocumentVersion is one published version, without its text. It never
// changes once published.
// @ A published version, without its text.
type LegalDocumentVersion struct {
	ID uuid.UUID `json:"id"`
	// ProjectID is nil for the platform's own documents.
	// @ Null for the platform's own documents.
	ProjectID *uuid.UUID        `json:"project_id"`
	Kind      LegalDocumentKind `json:"kind"`
	// @ `major.revision`, like `2.1`.
	Version LegalVersion `json:"version"`
	Change  LegalChange  `json:"change"`
	// @ What changed in this version.
	Summary string `json:"summary"`
	// @ Hex SHA-256 of the text. Acceptances carry it too.
	ContentHash string `json:"content_hash"`
	// @ When it starts to apply to people who already have an account.
	EffectiveAt time.Time `json:"effective_at"`
	PublishedAt time.Time `json:"published_at"`
	// WithdrawnAt is set when the major was taken back before its effective
	// date. Nobody has to accept it, and its text stays public.
	// @ When the major was taken back before it took effect, and null otherwise.
	WithdrawnAt *time.Time `json:"withdrawn_at"`
}

// LegalLanguage is a language a legal document is written in.
// @ A language a document is written in. Every version has `pt`, which is
// @ the default and the one that prevails.
type LegalLanguage string

const (
	// LegalPortuguese is the language every version has. It's the default,
	// and the one that prevails.
	LegalPortuguese LegalLanguage = "pt"
	LegalEnglish    LegalLanguage = "en"
)

// LegalTranslations are the languages a version may have besides Portuguese.
var LegalTranslations = []LegalLanguage{LegalEnglish}

// LegalText is a version as one language has it.
// @ A version's text in one language.
type LegalText struct {
	Language LegalLanguage `json:"language"`
	// @ What changed in this version.
	Summary string `json:"summary"`
	// @ The full text, in Markdown. Sanitize it if you render it to HTML.
	Content string `json:"content"`
	// @ Hex SHA-256 of this text. The acceptance of who read it carries it too.
	ContentHash string `json:"content_hash"`
}

// LegalDocument is a published version with its Markdown text.
// @ A published version with its text.
type LegalDocument struct {
	LegalDocumentVersion

	// Content is the Portuguese text, for who knows nothing of languages.
	// @ The full text in Portuguese, in Markdown. Sanitize it if you
	// @ render it to HTML. `summary` and `content_hash` are of this text.
	Content string `json:"content"`
	// Languages are all of the version's texts, Portuguese first.
	// @ The version in each of its languages, Portuguese first. Say which
	// @ one was shown when it's accepted.
	Languages []LegalText `db:",optional" json:"languages"`
	// DataProtectionContact is whom to ask about the project's data today. It
	// comes with every version of a project's privacy policy, and with nothing
	// else.
	// @ Whom to ask about the project's data, as it is today. Only on a
	// @ project's privacy policy, in any version, once the project set one.
	// @ It's public, and not part of the version's text.
	DataProtectionContact *DataProtectionContact `db:",optional" json:"data_protection_contact,omitempty"`
}

// Derive puts the Portuguese text among the languages. The others are rows of
// their own.
func (d *LegalDocument) Derive() {
	d.Languages = []LegalText{{Language: LegalPortuguese, Summary: d.Summary, Content: d.Content, ContentHash: d.ContentHash}}
}

// In returns the version's text in a language, and Portuguese for "". It's
// false when the version has no such language.
func (d *LegalDocument) In(language LegalLanguage) (LegalText, bool) {
	language = cmp.Or(language, LegalPortuguese)
	for _, text := range d.Languages {
		if text.Language == language {
			return text, true
		}
	}
	return LegalText{}, false
}

// ReadLegalDocument is a version, and which of its texts somebody read.
type ReadLegalDocument struct {
	LegalDocument

	Read LegalText
}

// LegalAcceptanceSource is how a version was accepted. Each is an explicit
// tick: nothing else counts as acceptance.
// @ Where the box was ticked: while signing up, while setting the first
// @ password after a social sign-up, while signed in, while creating a
// @ project, or while accepting the ownership of one.
type LegalAcceptanceSource string

const (
	LegalAcceptedAtSignUp      LegalAcceptanceSource = "sign_up"
	LegalAcceptedAtSetPassword LegalAcceptanceSource = "set_password"
	LegalAcceptedSignedIn      LegalAcceptanceSource = "signed_in"
	// The two moments somebody becomes a project's owner.
	LegalAcceptedAtProjectCreation   LegalAcceptanceSource = "project_creation"
	LegalAcceptedAtOwnershipTransfer LegalAcceptanceSource = "ownership_transfer"
)

// LegalAcceptance is the record that an actor accepted a version. It's
// append-only, and stays after the account is deleted.
// @ The record that someone accepted a version. It never changes.
type LegalAcceptance struct {
	ID        uuid.UUID         `json:"id"`
	ActorID   uuid.UUID         `json:"actor_id"`
	ProjectID *uuid.UUID        `json:"project_id"`
	Kind      LegalDocumentKind `json:"kind"`
	// @ The version accepted, as it was shown.
	Version LegalVersion `json:"version"`
	// Language is the one that was read, and ContentHash is of its text.
	// @ The language it was read in.
	Language LegalLanguage `json:"language"`
	// @ Hex SHA-256 of the text that was accepted.
	ContentHash string                `json:"content_hash"`
	Source      LegalAcceptanceSource `json:"source"`
	AcceptedAt  time.Time             `json:"accepted_at"`
	// ActorEmail is only on the admin listing, and nil once the account is
	// deleted.
	// @ Only on the list of acceptances, and absent once the account is deleted.
	ActorEmail *string `db:",optional" json:"actor_email,omitempty"`
}

// DocumentTick is one checkbox as the person saw it: the document, the
// version shown, and whether it was ticked.
// @ One checkbox, as the person left it.
type DocumentTick struct {
	Document LegalDocumentKind `json:"document" validate:"required" example:"terms"`
	// @ The version that was shown, like `2.1`.
	Version string `json:"version" validate:"required" example:"1.0"`
	// @ Whether the person ticked the box themselves.
	Accepted bool `json:"accepted" example:"true"`
	// Language is the one that was shown; empty is Portuguese.
	// @ The language it was shown in, `pt` when left out. One the version
	// @ doesn't have is refused.
	Language LegalLanguage `json:"language,omitempty"`
}

// @ Request body for publishing a version. There is no default for `change`.
type PublishLegalDocumentInput struct {
	ProjectID uuid.UUID         `json:"-"`
	Kind      LegalDocumentKind `json:"-"`
	Change    LegalChange       `json:"change" validate:"required"`
	// @ What changed, in a sentence or two. It's public.
	Summary string `json:"summary" validate:"required,max=1000"`
	// @ The full text, in Markdown. HTML in it is not rendered.
	Content string `json:"content" validate:"required,max=200000"`
	// EffectiveAt is only for a major; nil is the notice period from now.
	// @ When a major takes effect, at least 30 days from now. 30 days
	// @ when left out. Not for a revision.
	EffectiveAt *time.Time `json:"effective_at"`
	// AffectedUsers is how many people the owner was told a major reaches.
	// @ For a major: the project's active users, as shown to the owner.
	// @ It's `active_users` in the document's stats.
	AffectedUsers *int `json:"affected_users" validate:"omitempty,min=0"`
}

// LegalDraft is a project's text in progress, at most one per document.
// @ A text in progress.
type LegalDraft struct {
	ProjectID   uuid.UUID         `json:"project_id"`
	Kind        LegalDocumentKind `json:"kind"`
	Change      LegalChange       `json:"change"`
	Summary     string            `json:"summary"`
	Content     string            `json:"content"`
	EffectiveAt *time.Time        `json:"effective_at"`
	// PublishOn is the day it's scheduled for, like 2027-01-31, and nil when
	// it isn't.
	// @ The day it's scheduled for, like `2027-01-31`, and null when it isn't.
	PublishOn *string   `db:",optional"    json:"publish_on"`
	UpdatedAt time.Time `json:"updated_at"`
	// Hash names exactly this draft: scheduling sends it back, so nobody
	// approves a text that changed since they read it.
	// @ Names exactly this draft. Scheduling it sends it back.
	Hash string `db:",optional" json:"hash"`

	PublishAt   *time.Time `json:"-"`
	ScheduledBy *uuid.UUID `json:"-"`
}

// Derive fills PublishOn and Hash, which pins everything the draft would
// publish and not only its text.
func (d *LegalDraft) Derive() {
	if d.PublishAt != nil {
		d.PublishOn = new(d.PublishAt.In(Brasilia).Format(time.DateOnly))
	}
	effective := ""
	if d.EffectiveAt != nil {
		effective = d.EffectiveAt.UTC().Format(time.RFC3339Nano)
	}
	raw, _ := json.Marshal([]string{string(d.Change), d.Summary, d.Content, effective}) // strings always encode
	sum := sha256.Sum256(raw)
	d.Hash = hex.EncodeToString(sum[:])
}

// @ Request body for saving a draft.
type SaveLegalDraftInput struct {
	ProjectID uuid.UUID         `json:"-"`
	Kind      LegalDocumentKind `json:"-"`
	Change    LegalChange       `json:"change" validate:"required"`
	// @ What changed. It can wait, but publishing needs it.
	Summary *string `json:"summary" validate:"omitempty,max=1000"` // nil is still to be written
	// @ The full text, in Markdown.
	Content string `json:"content" validate:"required,max=200000"`
	// @ When a major takes effect. 30 days after it's published when left
	// @ out. Not for a revision.
	EffectiveAt *time.Time `json:"effective_at"`
}

// @ Request body for scheduling a draft.
type ScheduleLegalDraftInput struct {
	ProjectID uuid.UUID         `json:"-"`
	Kind      LegalDocumentKind `json:"-"`
	// @ The day to publish on, after today in Brasilia, like `2027-01-31`.
	PublishOn string `json:"publish_on" validate:"required"`
	// @ The `hash` of the draft that was read.
	Hash string `json:"hash" validate:"required"`
	// @ For a major, as when publishing it now.
	AffectedUsers *int `json:"affected_users" validate:"omitempty,min=0"`
}

// LegalStanding is one document as the store sees it for one person. DueAt
// is when the first version they haven't accepted takes effect, nil when
// they accepted the current major.
type LegalStanding struct {
	Kind             LegalDocumentKind
	Current          LegalVersion
	EffectiveAt      time.Time
	AcceptedMajor    *int
	AcceptedRevision *int
	DueAt            *time.Time
}

// Accepted is the newest version they accepted, nil for none.
func (s LegalStanding) Accepted() *LegalVersion {
	if s.AcceptedMajor == nil || s.AcceptedRevision == nil {
		return nil
	}
	return &LegalVersion{Major: *s.AcceptedMajor, Revision: *s.AcceptedRevision}
}

// @ Where the caller stands with one document.
type LegalStatus struct {
	Kind LegalDocumentKind `json:"kind"`
	// @ The version to show and accept.
	CurrentVersion LegalVersion `json:"current_version"`
	// @ When the current version takes effect, or did.
	EffectiveAt time.Time `json:"effective_at"`
	// @ The newest version the caller accepted.
	AcceptedVersion *LegalVersion `json:"accepted_version"`
	// @ Whether the caller has to accept the current version. Never for a super admin.
	NeedsAcceptance bool `json:"needs_acceptance"`
	// @ Until when, and null when nothing is needed. It's earlier than
	// @ `effective_at` for someone who missed a previous major too.
	Deadline *time.Time `json:"deadline"`
}

// MyLegalDocuments is the caller's status with every document of their scope.
// @ The caller's status with every published document of their scope.
type MyLegalDocuments struct {
	// @ Whether other routes refuse the caller until they accept.
	Blocked bool          `json:"blocked"`
	Items   []LegalStatus `json:"items"`
}

// AgreementState is where a project stands with the project agreement.
type AgreementState string

const (
	// AgreementNotPublished: there is nothing to accept yet.
	AgreementNotPublished AgreementState = "not_published"
	AgreementAccepted     AgreementState = "accepted"
	// AgreementMigrated: the project is older than the agreement, whose first
	// major covers it without anybody having ticked it.
	AgreementMigrated AgreementState = "migrated"
	// AgreementExempt: the owner is a super admin or a service.
	AgreementExempt AgreementState = "exempt"
	// AgreementPending: the owner has until Deadline.
	AgreementPending AgreementState = "pending"
	AgreementOverdue AgreementState = "overdue"
)

// ProjectAgreement is a project's standing with the agreement, as its owner
// and admins see it.
// @ A project's standing with the project agreement.
type ProjectAgreement struct {
	// @ `migrated` is a project older than the agreement: it counts as
	// @ having accepted its first major. `exempt` belongs to a super admin
	// @ or a service, who never need to accept. `pending` has until
	// @ `deadline`, and `overdue` is past it.
	State AgreementState `json:"state"`
	// @ The version to show the owner, null while none is published.
	CurrentVersion *LegalVersion `json:"current_version"`
	// @ Until when the owner has to accept, null when nothing is needed.
	Deadline *time.Time `json:"deadline"`
	// SignInBlocked is whether the project's users can't sign in because of
	// it.
	// @ Whether nobody can sign in to the project because of it. Never
	// @ while enforcement is off.
	SignInBlocked bool `json:"sign_in_blocked"`
}

// AgreementStanding is the same as the store has it.
type AgreementStanding struct {
	ProjectID uuid.UUID
	OwnerID   uuid.UUID
	Migrated  bool
	Exempt    bool
	// SignedMajor is the newest major the owner accepted, 0 for none.
	SignedMajor int
	// AcceptedMajor counts what the migration gave the project too.
	AcceptedMajor int
	DueAt         *time.Time
}

// LegalVersionStats counts, among the active people who have to accept, who
// a version is accepted by (itself or a later major) and who it isn't.
// @ One version's numbers.
type LegalVersionStats struct {
	Version     LegalVersion `json:"version"`
	Change      LegalChange  `json:"change"`
	PublishedAt time.Time    `json:"published_at"`
	EffectiveAt time.Time    `json:"effective_at"`
	WithdrawnAt *time.Time   `json:"withdrawn_at"`
	// @ Active people who accepted this major or a later one.
	Accepted int `json:"accepted"`
	// @ Active people who didn't. Zero for a withdrawn version.
	Pending int `json:"pending"`
}

// @ Who accepted a document, in numbers.
type LegalStats struct {
	// @ The scope's active people right now, whom a new major would reach.
	ActiveUsers int                 `json:"active_users"`
	Versions    []LegalVersionStats `json:"versions"`
}

// LegalNoticePurpose is why an email about a major goes out.
type LegalNoticePurpose string

const (
	LegalAnnouncement LegalNoticePurpose = "announcement"
	LegalReminder     LegalNoticePurpose = "reminder"
)

// LegalNotice is one email about a major, to everyone it concerns. There is
// at most one of each purpose per major.
type LegalNotice struct {
	DocumentID uuid.UUID
	Purpose    LegalNoticePurpose
	// PublisherID hears about failures. Nil is the platform.
	PublisherID *uuid.UUID `db:",optional"`
	FinishedAt  *time.Time `db:",optional"`
}

// LegalNoticeRecipient is one person whose email a worker took on.
type LegalNoticeRecipient struct {
	ActorID  uuid.UUID
	Email    string
	Attempts int
}

// LegalNoticeProgress is what is left of a notice.
type LegalNoticeProgress struct {
	Pending       int
	Failed        int
	NextAttemptAt time.Time
}

// The in-app notifications about legal documents. Their reference is the
// version that introduced the major.
const (
	NotificationLegalPublished    = "legal_document_published"
	NotificationLegalWithdrawn    = "legal_document_withdrawn"
	NotificationLegalNoticeFailed = "legal_notice_failed"
	NotificationLegalUnscheduled  = "legal_draft_unscheduled"
)
