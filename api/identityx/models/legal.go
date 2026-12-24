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
type LegalChange string

const (
	LegalMajor    LegalChange = "major"
	LegalRevision LegalChange = "revision"
)

// LegalVersion is a document's version, written major.revision ("2.1").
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
type LegalDocumentVersion struct {
	ID uuid.UUID `json:"id"`
	// ProjectID is nil for the platform's own documents.
	ProjectID   *uuid.UUID        `json:"project_id"`
	Kind        LegalDocumentKind `json:"kind"`
	Version     LegalVersion      `json:"version"`
	Change      LegalChange       `json:"change"`
	Summary     string            `json:"summary"`
	ContentHash string            `json:"content_hash"`
	EffectiveAt time.Time         `json:"effective_at"`
	PublishedAt time.Time         `json:"published_at"`
	// WithdrawnAt is set when the major was taken back before its effective
	// date. Nobody has to accept it, and its text stays public.
	WithdrawnAt *time.Time `json:"withdrawn_at"`
}

// LegalLanguage is a language a legal document is written in.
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
type LegalText struct {
	Language    LegalLanguage `json:"language"`
	Summary     string        `json:"summary"`
	Content     string        `json:"content"`
	ContentHash string        `json:"content_hash"`
}

// LegalDocument is a published version with its Markdown text.
type LegalDocument struct {
	LegalDocumentVersion

	// Content is the Portuguese text, for who knows nothing of languages.
	Content string `json:"content"`
	// Languages are all of the version's texts, Portuguese first.
	Languages []LegalText `db:",optional" json:"languages"`
	// DataProtectionContact is whom to ask about the project's data today. It
	// comes with every version of a project's privacy policy, and with nothing
	// else.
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
type LegalAcceptance struct {
	ID        uuid.UUID         `json:"id"`
	ActorID   uuid.UUID         `json:"actor_id"`
	ProjectID *uuid.UUID        `json:"project_id"`
	Kind      LegalDocumentKind `json:"kind"`
	Version   LegalVersion      `json:"version"`
	// Language is the one that was read, and ContentHash is of its text.
	Language    LegalLanguage         `json:"language"`
	ContentHash string                `json:"content_hash"`
	Source      LegalAcceptanceSource `json:"source"`
	AcceptedAt  time.Time             `json:"accepted_at"`
	// ActorEmail is only on the admin listing, and nil once the account is
	// deleted.
	ActorEmail *string `db:",optional" json:"actor_email,omitempty"`
}

// DocumentTick is one checkbox as the person saw it: the document, the
// version shown, and whether it was ticked.
type DocumentTick struct {
	Document LegalDocumentKind `json:"document"`
	Version  string            `json:"version"`
	Accepted bool              `json:"accepted"`
	// Language is the one that was shown; empty is Portuguese.
	Language LegalLanguage `json:"language,omitempty"`
}

type PublishLegalDocumentInput struct {
	ProjectID uuid.UUID
	Kind      LegalDocumentKind
	Change    LegalChange
	Summary   string
	Content   string
	// EffectiveAt is only for a major; nil is the notice period from now.
	EffectiveAt *time.Time
	// AffectedUsers is how many people the owner was told a major reaches.
	AffectedUsers *int
}

// LegalDraft is a project's text in progress, at most one per document.
type LegalDraft struct {
	ProjectID   uuid.UUID         `json:"project_id"`
	Kind        LegalDocumentKind `json:"kind"`
	Change      LegalChange       `json:"change"`
	Summary     string            `json:"summary"`
	Content     string            `json:"content"`
	EffectiveAt *time.Time        `json:"effective_at"`
	// PublishOn is the day it's scheduled for, like 2027-01-31, and nil when
	// it isn't.
	PublishOn *string   `db:",optional"    json:"publish_on"`
	UpdatedAt time.Time `json:"updated_at"`
	// Hash names exactly this draft: scheduling sends it back, so nobody
	// approves a text that changed since they read it.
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

type SaveLegalDraftInput struct {
	ProjectID   uuid.UUID
	Kind        LegalDocumentKind
	Change      LegalChange
	Summary     *string // nil is still to be written
	Content     string
	EffectiveAt *time.Time
}

type ScheduleLegalDraftInput struct {
	ProjectID     uuid.UUID
	Kind          LegalDocumentKind
	PublishOn     string
	Hash          string
	AffectedUsers *int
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

// LegalStatus is where the caller stands with one document.
type LegalStatus struct {
	Kind            LegalDocumentKind `json:"kind"`
	CurrentVersion  LegalVersion      `json:"current_version"`
	EffectiveAt     time.Time         `json:"effective_at"`
	AcceptedVersion *LegalVersion     `json:"accepted_version"`
	NeedsAcceptance bool              `json:"needs_acceptance"`
	Deadline        *time.Time        `json:"deadline"`
}

// MyLegalDocuments is the caller's status with every document of their scope.
type MyLegalDocuments struct {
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
type ProjectAgreement struct {
	State          AgreementState `json:"state"`
	CurrentVersion *LegalVersion  `json:"current_version"`
	Deadline       *time.Time     `json:"deadline"`
	// SignInBlocked is whether the project's users can't sign in because of
	// it.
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
type LegalVersionStats struct {
	Version     LegalVersion `json:"version"`
	Change      LegalChange  `json:"change"`
	PublishedAt time.Time    `json:"published_at"`
	EffectiveAt time.Time    `json:"effective_at"`
	WithdrawnAt *time.Time   `json:"withdrawn_at"`
	Accepted    int          `json:"accepted"`
	Pending     int          `json:"pending"`
}

type LegalStats struct {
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
