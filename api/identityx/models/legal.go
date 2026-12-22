package models

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"
)

// LegalDocumentKind is a document people accept. Each kind has its own
// versions, for the platform and for each project.
type LegalDocumentKind string

const (
	LegalTerms         LegalDocumentKind = "terms"
	LegalPrivacyPolicy LegalDocumentKind = "privacy_policy"
)

// UserLegalDocuments are the kinds every human accepts in their scope.
var UserLegalDocuments = []LegalDocumentKind{LegalTerms, LegalPrivacyPolicy}

// Name is the kind as a person reads it.
func (k LegalDocumentKind) Name() string {
	if k == LegalPrivacyPolicy {
		return "Privacy Policy"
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
}

// LegalDocument is a published version with its Markdown text.
type LegalDocument struct {
	LegalDocumentVersion

	Content string `json:"content"`
}

// LegalAcceptanceSource is how a version was accepted. Each is an explicit
// tick: nothing else counts as acceptance.
type LegalAcceptanceSource string

const (
	LegalAcceptedAtSignUp      LegalAcceptanceSource = "sign_up"
	LegalAcceptedAtSetPassword LegalAcceptanceSource = "set_password"
	LegalAcceptedSignedIn      LegalAcceptanceSource = "signed_in"
)

// LegalAcceptance is the record that an actor accepted a version. It's
// append-only, and stays after the account is deleted.
type LegalAcceptance struct {
	ID          uuid.UUID             `json:"id"`
	ActorID     uuid.UUID             `json:"actor_id"`
	ProjectID   *uuid.UUID            `json:"project_id"`
	Kind        LegalDocumentKind     `json:"kind"`
	Version     LegalVersion          `json:"version"`
	ContentHash string                `json:"content_hash"`
	Source      LegalAcceptanceSource `json:"source"`
	AcceptedAt  time.Time             `json:"accepted_at"`
	// ActorEmail is only on the admin listing, and nil once the account is
	// deleted.
	ActorEmail *string `json:"actor_email,omitempty"`
}

// NewLegalAcceptance is what RecordAcceptance stores.
type NewLegalAcceptance struct {
	ActorID     uuid.UUID
	DocumentID  uuid.UUID
	ContentHash string
	Source      LegalAcceptanceSource
	IP          *string
	UserAgent   *string
	EmailHash   *string
}

// DocumentTick is one checkbox as the person saw it: the document, the
// version shown, and whether it was ticked.
type DocumentTick struct {
	Document LegalDocumentKind `json:"document"`
	Version  string            `json:"version"`
	Accepted bool              `json:"accepted"`
}

type PublishLegalDocumentInput struct {
	ProjectID uuid.UUID
	Kind      LegalDocumentKind
	Change    LegalChange
	Summary   string
	Content   string
}
