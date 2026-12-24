// Package legal_documents is the legal documents feature: the terms of
// service and the privacy policy, of the platform and of each project, and
// the record of who accepted which version (ADR-0030). Build wires it.
//
// The operations publish versions, read them, and record acceptances.
// Sign-up and set-password cross them to check and store the ticks they were
// sent, and the boot to publish the platform's own documents.
package legal_documents

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/jobs"
)

// NoticePeriod is the least time between a major's publication and its
// effect, and how long it is when nobody says otherwise: the notice customary in Brazilian consumer law, and room for the LGPD art. 9
// §6 duty to tell people about a change.
const NoticePeriod = 30 * 24 * time.Hour

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	// Hasher keeps a trace of the email on each acceptance.
	Hasher *keyedhash.Hasher
	Audit  *audit.Log
	// Jobs says that there are notices to send, and purges the edge cache for
	// a publication outside a request.
	Jobs jobs.Enqueuer
	Tx   database.TxRunner
	// Required refuses a sign-up or a first password with a missing tick, and
	// blocks who hasn't accepted a major in effect. While it's off, notices
	// still go out and a tick that is sent is still checked and recorded.
	Required bool
	// Verification hears of what a project is verified by: its documents, and
	// the agreement its owner accepts. It also has the contact that a
	// project's privacy policy shows.
	Verification *verification.Operations
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// checkKind refuses a document the scope doesn't have: only the platform has
// a project agreement.
func checkKind(kind models.LegalDocumentKind, projectID *uuid.UUID) error {
	kinds := models.UserLegalDocuments
	if projectID == nil {
		kinds = models.PlatformLegalDocuments
	}
	if !slices.Contains(kinds, kind) {
		return errs.ErrInvalidLegalDocumentKind
	}
	return nil
}

// ── reading ───────────────────────────────────────────────────────────────

// GetPlatformLegalDocument returns the platform's newest published version.
func (o *Operations) GetPlatformLegalDocument(ctx context.Context, kind models.LegalDocumentKind) (*models.LegalDocument, error) {
	return o.current(ctx, kind, nil)
}

// GetProjectLegalDocument returns the project's newest published version.
func (o *Operations) GetProjectLegalDocument(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDocument, error) {
	return o.current(ctx, kind, &projectID)
}

func (o *Operations) current(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error) {
	err := checkKind(kind, projectID)
	if err != nil {
		return nil, err
	}
	doc, err := o.DB.GetCurrentLegalDocument(ctx, sqlc.GetCurrentLegalDocumentParams{Kind: kind, ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	err = o.addTranslations(ctx, doc)
	if err != nil {
		return nil, err
	}
	err = o.addContact(ctx, doc)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.LegalDocument(projectID, kind))
	return doc, nil
}

// ListPlatformLegalDocumentVersions lists the platform's published versions.
func (o *Operations) ListPlatformLegalDocumentVersions(ctx context.Context, kind models.LegalDocumentKind) ([]models.LegalDocumentVersion, error) {
	return o.versions(ctx, kind, nil)
}

// ListProjectLegalDocumentVersions lists the project's published versions.
func (o *Operations) ListProjectLegalDocumentVersions(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) ([]models.LegalDocumentVersion, error) {
	return o.versions(ctx, kind, &projectID)
}

func (o *Operations) versions(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalDocumentVersion, error) {
	err := checkKind(kind, projectID)
	if err != nil {
		return nil, err
	}
	list, err := o.DB.ListLegalDocumentVersions(ctx, sqlc.ListLegalDocumentVersionsParams{Kind: kind, ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.LegalDocument(projectID, kind))
	return list, nil
}

// GetPlatformLegalDocumentVersion returns one of the platform's versions.
func (o *Operations) GetPlatformLegalDocumentVersion(ctx context.Context, kind models.LegalDocumentKind, version string) (*models.LegalDocument, error) {
	return o.version(ctx, kind, nil, version)
}

// GetProjectLegalDocumentVersion returns one of the project's versions.
func (o *Operations) GetProjectLegalDocumentVersion(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind, version string) (*models.LegalDocument, error) {
	return o.version(ctx, kind, &projectID, version)
}

func (o *Operations) version(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, version string) (*models.LegalDocument, error) {
	doc, err := o.find(ctx, kind, projectID, version)
	if err != nil {
		return nil, err
	}
	err = o.addContact(ctx, doc)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.LegalDocument(projectID, kind))
	return doc, nil
}

// addContact puts whom to ask about the project's data next to its privacy
// policy. It isn't part of the version, whose text never changes: every
// version shows today's contact.
func (o *Operations) addContact(ctx context.Context, doc *models.LegalDocument) error {
	if doc.ProjectID == nil || doc.Kind != models.LegalPrivacyPolicy {
		return nil
	}
	var err error
	doc.DataProtectionContact, err = o.Verification.PublicContact(ctx, *doc.ProjectID)
	return err
}

// find is a version with every language it has.
func (o *Operations) find(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, version string) (*models.LegalDocument, error) {
	err := checkKind(kind, projectID)
	if err != nil {
		return nil, err
	}
	v, err := models.ParseLegalVersion(version)
	if err != nil {
		return nil, errs.ErrInvalidLegalVersion
	}
	doc, err := o.DB.GetLegalDocumentVersion(ctx, sqlc.GetLegalDocumentVersionParams{Kind: kind, ProjectID: projectID, Major: v.Major, Revision: v.Revision})
	if err != nil {
		return nil, err
	}
	return doc, o.addTranslations(ctx, doc)
}

// addTranslations puts the version's other languages in a document that was
// just read, which only has the Portuguese text.
func (o *Operations) addTranslations(ctx context.Context, doc *models.LegalDocument) error {
	translations, err := o.DB.ListLegalTranslations(ctx, doc.ID)
	doc.Languages = append(doc.Languages, translations...)
	return err
}

// ── publishing ────────────────────────────────────────────────────────────

// PublishProjectLegalDocument publishes the next version of a project's
// document. The caller says whether it's a major or a revision, and that
// decides the number.
//
// A revision applies at once and tells nobody. A major takes effect after
// NoticePeriod or later and tells every active user, so only the owner in
// person publishes one, and only knowing how many people that is.
func (o *Operations) PublishProjectLegalDocument(ctx context.Context, caller *models.Identity, in models.PublishLegalDocumentInput) (*models.LegalDocument, error) {
	err := o.checkPublisher(ctx, in.ProjectID, in.Kind, in.Change)
	if err != nil {
		return nil, err
	}
	next := models.LegalDocument{
		Kind:    in.Kind,
		Change:  in.Change,
		Summary: strings.TrimSpace(in.Summary),
		Content: in.Content,
	}
	if next.Summary == "" || strings.TrimSpace(next.Content) == "" {
		return nil, errs.ErrLegalDocumentEmpty
	}
	err = checkEffectiveAt(in.Change, in.EffectiveAt, time.Now())
	if err != nil {
		return nil, err
	}
	if in.EffectiveAt != nil {
		next.EffectiveAt = *in.EffectiveAt
	}
	project, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}

	var published *models.LegalDocument
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var reached int
		published, reached, err = o.publishNext(ctx, project, next, publication{publisher: &caller.Sub.ID})
		if err != nil {
			return err
		}
		if in.Change == models.LegalMajor {
			return confirmAffected(in.AffectedUsers, reached)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.LegalDocument(&in.ProjectID, in.Kind))
	if in.Change == models.LegalMajor {
		o.sendNotice(ctx, published.ID, models.LegalAnnouncement)
	}
	o.Verification.Refresh(ctx, in.ProjectID)
	return published, nil
}

// checkPublisher lets an admin through for a revision, and nobody but the
// owner in person for a major.
func (o *Operations) checkPublisher(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind, change models.LegalChange) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	err = checkKind(kind, &projectID)
	if err != nil {
		return err
	}
	switch change {
	case models.LegalRevision:
		return nil
	case models.LegalMajor:
		return o.Authz.CheckProjectOwner(ctx, projectID)
	}
	return errs.ErrInvalidLegalChange
}

// checkEffectiveAt refuses a date a version published at publishedAt can't
// have. Nil is always fine.
func checkEffectiveAt(change models.LegalChange, effectiveAt *time.Time, publishedAt time.Time) error {
	switch {
	case effectiveAt == nil:
		return nil
	case change != models.LegalMajor:
		return errs.ErrLegalRevisionEffectiveDate
	case effectiveAt.Before(publishedAt.Add(NoticePeriod)):
		return errs.ErrLegalNoticeTooShort
	}
	return nil
}

func confirmAffected(confirmed *int, affected int) error {
	if confirmed == nil || *confirmed != affected {
		return &errs.LegalAffectedUsersMismatchError{AffectedUsers: affected}
	}
	return nil
}

// publication is who is behind a version.
type publication struct {
	// publisher hears about notices that fail. Nil is the platform.
	publisher *uuid.UUID
	// scheduledBy is set when a job publishes for somebody.
	scheduledBy *uuid.UUID
}

// publishNext stores the project's next version, in the caller's
// transaction, and for a major the notices that go with it. It returns how
// many people a major reached. The rules it checks are checked before it
// writes anything.
func (o *Operations) publishNext(ctx context.Context, project *models.Project, next models.LegalDocument, by publication) (*models.LegalDocument, int, error) {
	now, err := o.lockVersions(ctx, next.Kind, &project.ID)
	if err != nil {
		return nil, 0, err
	}
	err = now.allow(next.Change, next.Content)
	if err != nil {
		return nil, 0, err
	}
	next.ProjectID = &project.ID
	next.Version = now.next(next.Change)
	published, err := o.publish(ctx, next, now.current, by)
	if err != nil {
		return nil, 0, err
	}
	err = o.dropPublishedDraft(ctx, published)
	if err != nil || next.Change != models.LegalMajor {
		return published, 0, err
	}
	reached, err := o.announce(ctx, published, project, by.publisher)
	return published, reached, err
}

// versions is where a document's numbering stands.
type versions struct {
	// current is what people are asked to accept, nil when there is none.
	current *models.LegalDocument
	// latest is the newest version ever published. It's another one than
	// current when that was withdrawn.
	latest *models.LegalDocument
}

// allow reports why a version can't come next.
func (v versions) allow(change models.LegalChange, content string) error {
	if v.current == nil {
		if change != models.LegalMajor {
			return errs.ErrFirstLegalVersionNotMajor
		}
		return nil
	}
	if v.current.Content == content {
		return errs.ErrLegalDocumentUnchanged
	}
	return nil
}

func (v versions) next(change models.LegalChange) models.LegalVersion {
	if change == models.LegalRevision {
		return v.current.Version.Next(change)
	}
	var latest models.LegalVersion
	if v.latest != nil {
		latest = v.latest.Version
	}
	return latest.Next(change)
}

// lockVersions takes the document's publishing lock and reads its versions.
func (o *Operations) lockVersions(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (versions, error) {
	err := o.DB.LockLegalPublishing(ctx, sqlc.LockLegalPublishingParams{Kind: string(kind), ProjectID: projectID})
	if err != nil {
		return versions{}, err
	}
	return o.readVersions(ctx, kind, projectID)
}

func (o *Operations) readVersions(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (versions, error) {
	latest, err := orNone(o.DB.GetLatestLegalDocument(ctx, sqlc.GetLatestLegalDocumentParams{Kind: kind, ProjectID: projectID}))
	if err == nil && latest != nil {
		err = o.addTranslations(ctx, latest)
	}
	if err != nil || latest == nil || latest.WithdrawnAt == nil {
		return versions{current: latest, latest: latest}, err
	}
	current, err := o.currentOrNone(ctx, kind, projectID)
	return versions{current: current, latest: latest}, err
}

func (o *Operations) currentOrNone(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error) {
	return orNone(o.DB.GetCurrentLegalDocument(ctx, sqlc.GetCurrentLegalDocumentParams{Kind: kind, ProjectID: projectID}))
}

// orNone turns a missing row into nil.
func orNone[T any](row *T, err error) (*T, error) {
	if errors.Is(err, database.ErrNotFound) {
		return nil, nil //nolint:nilnil // none is an answer here
	}
	return row, err
}

// publish stores the version and its audit entry, in the caller's
// transaction. With no EffectiveAt, a major gets NoticePeriod from now, and a
// revision applies at once, or with its major when that is still to come.
func (o *Operations) publish(ctx context.Context, doc models.LegalDocument, current *models.LegalDocument, by publication) (*models.LegalDocument, error) {
	now := time.Now()
	switch {
	case doc.Change == models.LegalMajor && doc.EffectiveAt.IsZero():
		doc.EffectiveAt = now.Add(NoticePeriod)
	case doc.Change == models.LegalRevision:
		doc.EffectiveAt = now
		if current != nil && current.EffectiveAt.After(now) {
			doc.EffectiveAt = current.EffectiveAt
		}
	}
	published, err := o.DB.InsertLegalDocument(ctx, sqlc.InsertLegalDocumentParams{
		Kind:        doc.Kind,
		ProjectID:   doc.ProjectID,
		Major:       doc.Version.Major,
		Revision:    doc.Version.Revision,
		Change:      doc.Change,
		Summary:     doc.Summary,
		Content:     doc.Content,
		ContentHash: contentHash(doc.Content),
		EffectiveAt: doc.EffectiveAt,
	})
	if err != nil {
		return nil, err
	}
	for _, text := range doc.Languages {
		text.ContentHash = contentHash(text.Content)
		err = o.DB.InsertLegalTranslation(ctx, sqlc.InsertLegalTranslationParams{
			DocumentID: published.ID, Language: text.Language, Summary: text.Summary, Content: text.Content, ContentHash: text.ContentHash,
		})
		if err != nil {
			return nil, err
		}
		published.Languages = append(published.Languages, text)
	}
	after := documentFields(published)
	if by.scheduledBy != nil {
		after["scheduled_by"] = by.scheduledBy
	}
	err = o.Audit.Record(ctx, audit.Event{
		Action:    models.AuditLegalDocumentPublished,
		Target:    &published.ID,
		ProjectID: published.ProjectID,
		After:     after,
	})
	if err != nil {
		return nil, err
	}
	return published, nil
}

func documentFields(doc *models.LegalDocument) audit.Fields {
	return audit.Fields{
		"kind":         doc.Kind,
		"version":      doc.Version.String(),
		"change":       doc.Change,
		"effective_at": doc.EffectiveAt.UTC().Format(time.RFC3339),
	}
}

// ── withdrawing ───────────────────────────────────────────────────────────

// WithdrawProjectLegalDocument takes back a major that isn't in effect yet,
// with its revisions. The version before it is current again. Only the owner
// in person may.
func (o *Operations) WithdrawProjectLegalDocument(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind, version string) (*models.LegalDocument, error) {
	err := o.Authz.CheckProjectOwner(ctx, projectID)
	if err != nil {
		return nil, err
	}
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return o.withdraw(ctx, kind, project, version)
}

// WithdrawPlatformLegalDocument is WithdrawProjectLegalDocument for the
// platform's own document, by a super admin. The file in the repo needs a
// new major afterwards: the withdrawn one is never published again.
func (o *Operations) WithdrawPlatformLegalDocument(ctx context.Context, kind models.LegalDocumentKind, version string) (*models.LegalDocument, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleSuperAdmin)
	if err != nil {
		return nil, err
	}
	return o.withdraw(ctx, kind, nil, version)
}

func (o *Operations) withdraw(ctx context.Context, kind models.LegalDocumentKind, project *models.Project, version string) (*models.LegalDocument, error) {
	var projectID *uuid.UUID
	if project != nil {
		projectID = &project.ID
	}
	var doc *models.LegalDocument
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.LockLegalPublishing(ctx, sqlc.LockLegalPublishingParams{Kind: string(kind), ProjectID: projectID})
		if err != nil {
			return err
		}
		doc, err = o.find(ctx, kind, projectID, version)
		if err != nil {
			return err
		}
		// The answer is the same to who asks twice.
		if doc.WithdrawnAt != nil {
			return errs.ErrLegalDocumentWithdrawn
		}
		if !doc.EffectiveAt.After(time.Now()) {
			return errs.ErrLegalDocumentInEffect
		}
		ids, err := o.DB.WithdrawLegalMajor(ctx, sqlc.WithdrawLegalMajorParams{Kind: kind, ProjectID: projectID, Major: doc.Version.Major})
		if err != nil {
			return err
		}
		doc, err = o.DB.GetLegalDocumentByID(ctx, doc.ID)
		if err != nil {
			return err
		}
		err = o.addTranslations(ctx, doc)
		if err != nil {
			return err
		}
		err = o.Audit.Record(ctx, audit.Event{
			Action: models.AuditLegalDocumentWithdrawn, Target: &doc.ID, ProjectID: projectID, After: documentFields(doc),
		})
		if err != nil {
			return err
		}
		return o.announceWithdrawal(ctx, doc, project, ids)
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.LegalDocument(projectID, kind))
	if projectID != nil {
		o.Verification.Refresh(ctx, *projectID)
	}
	return doc, nil
}

// contentHash pins the text an acceptance was given for.
func contentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
