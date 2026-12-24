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
	"IdentityX/internal/emails"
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

// NoticePeriod is how long after its publication a major takes effect: the
// notice customary in Brazilian consumer law, and room for the LGPD art. 9
// §6 duty to tell people about a change.
const NoticePeriod = 30 * 24 * time.Hour

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	// Hasher keeps a trace of the email on each acceptance.
	Hasher *keyedhash.Hasher
	Audit  *audit.Log
	// Jobs sends a new major's notice, and purges the edge cache for a
	// publication outside a request.
	Jobs jobs.Enqueuer
	Tx   database.TxRunner
	// Required refuses a sign-up or a first password with a missing tick.
	// While it's off a tick that is sent is still checked and recorded.
	Required bool
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func checkKind(kind models.LegalDocumentKind) error {
	if !slices.Contains(models.UserLegalDocuments, kind) {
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
	err := checkKind(kind)
	if err != nil {
		return nil, err
	}
	doc, err := o.DB.GetCurrentLegalDocument(ctx, sqlc.GetCurrentLegalDocumentParams{Kind: kind, ProjectID: projectID})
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
	err := checkKind(kind)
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
	httpcache.Tag(ctx, cachetags.LegalDocument(projectID, kind))
	return doc, nil
}

func (o *Operations) find(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, version string) (*models.LegalDocument, error) {
	err := checkKind(kind)
	if err != nil {
		return nil, err
	}
	v, err := models.ParseLegalVersion(version)
	if err != nil {
		return nil, errs.ErrInvalidLegalVersion
	}
	return o.DB.GetLegalDocumentVersion(ctx, sqlc.GetLegalDocumentVersionParams{Kind: kind, ProjectID: projectID, Major: v.Major, Revision: v.Revision})
}

// ── publishing ────────────────────────────────────────────────────────────

// PublishProjectLegalDocument publishes the next version of a project's
// document. The caller says whether it's a major or a revision, and that
// decides the number. A major takes effect after NoticePeriod and its notice
// is queued for every user. A revision applies at once and tells nobody.
func (o *Operations) PublishProjectLegalDocument(ctx context.Context, in models.PublishLegalDocumentInput) (*models.LegalDocument, error) {
	err := o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	err = checkKind(in.Kind)
	if err != nil {
		return nil, err
	}
	if in.Change != models.LegalMajor && in.Change != models.LegalRevision {
		return nil, errs.ErrInvalidLegalChange
	}
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Summary == "" || strings.TrimSpace(in.Content) == "" {
		return nil, errs.ErrLegalDocumentEmpty
	}
	project, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}

	var published *models.LegalDocument
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := o.lockCurrent(ctx, in.Kind, &in.ProjectID)
		if err != nil {
			return err
		}
		var latest models.LegalVersion
		if current != nil {
			latest = current.Version
			if current.Content == in.Content {
				return errs.ErrLegalDocumentUnchanged
			}
		} else if in.Change != models.LegalMajor {
			return errs.ErrFirstLegalVersionNotMajor
		}
		published, err = o.publish(ctx, models.LegalDocument{
			ProjectID: &in.ProjectID,
			Kind:      in.Kind,
			Version:   latest.Next(in.Change),
			Change:    in.Change,
			Summary:   in.Summary,
			Content:   in.Content,
		}, current)
		if err != nil {
			return err
		}
		if in.Change != models.LegalMajor {
			return nil
		}
		// Queued before the commit, so a version never goes out without its
		// notice. If the commit fails, the job finds no version and gives up.
		return o.Jobs.Enqueue(ctx, emails.NewLegalUpdate(project, published))
	})
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.LegalDocument(&in.ProjectID, in.Kind))
	return published, nil
}

// lockCurrent takes the document's publishing lock and returns its newest
// version, nil when there is none.
func (o *Operations) lockCurrent(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error) {
	err := o.DB.LockLegalPublishing(ctx, sqlc.LockLegalPublishingParams{Kind: string(kind), ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	return o.currentOrNone(ctx, kind, projectID)
}

func (o *Operations) currentOrNone(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error) {
	doc, err := o.DB.GetCurrentLegalDocument(ctx, sqlc.GetCurrentLegalDocumentParams{Kind: kind, ProjectID: projectID})
	if errors.Is(err, database.ErrNotFound) {
		return nil, nil //nolint:nilnil // none is an answer here
	}
	return doc, err
}

// publish stores the version and its audit entry, in the caller's
// transaction. With no EffectiveAt, a major gets NoticePeriod from now, and a
// revision applies at once, or with its major when that is still to come.
func (o *Operations) publish(ctx context.Context, doc models.LegalDocument, current *models.LegalDocument) (*models.LegalDocument, error) {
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
	err = o.Audit.Record(ctx, audit.Event{
		Action:    models.AuditLegalDocumentPublished,
		Target:    &published.ID,
		ProjectID: published.ProjectID,
		After: audit.Fields{
			"kind":         published.Kind,
			"version":      published.Version.String(),
			"change":       published.Change,
			"effective_at": published.EffectiveAt.UTC().Format(time.RFC3339),
		},
	})
	if err != nil {
		return nil, err
	}
	return published, nil
}

// contentHash pins the text an acceptance was given for.
func contentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
