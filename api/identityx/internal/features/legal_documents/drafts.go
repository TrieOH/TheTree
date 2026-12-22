package legal_documents

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/models"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

// draftHash pins everything a draft would publish, not only its text.
func draftHash(d *models.LegalDraft) string {
	effective := ""
	if d.EffectiveAt != nil {
		effective = d.EffectiveAt.UTC().Format(time.RFC3339Nano)
	}
	raw, _ := json.Marshal([]string{string(d.Change), d.Summary, d.Content, effective}) // strings always encode
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// draftEvent has no target: a draft is named by its project and document.
func draftEvent(action models.AuditAction, draft *models.LegalDraft) audit.Event {
	return audit.Event{
		Action:    action,
		ProjectID: &draft.ProjectID,
		After:     audit.Fields{"kind": draft.Kind, "change": draft.Change, "publish_on": draft.PublishOn},
	}
}

func (o *Operations) checkDrafter(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) error {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	return checkKind(kind, &projectID)
}

// GetProjectLegalDraft returns the document's draft, for the project's owner
// and admins.
func (o *Operations) GetProjectLegalDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDraft, error) {
	err := o.checkDrafter(ctx, projectID, kind)
	if err != nil {
		return nil, err
	}
	return o.Drafts.GetDraft(ctx, projectID, kind)
}

// SaveProjectLegalDraft creates or replaces the document's draft. An admin
// may draft a major too: publishing it is what needs the owner.
func (o *Operations) SaveProjectLegalDraft(ctx context.Context, in models.SaveLegalDraftInput) (*models.LegalDraft, error) {
	err := o.checkDrafter(ctx, in.ProjectID, in.Kind)
	if err != nil {
		return nil, err
	}
	if in.Change != models.LegalMajor && in.Change != models.LegalRevision {
		return nil, errs.ErrInvalidLegalChange
	}
	if in.Change == models.LegalRevision && in.EffectiveAt != nil {
		return nil, errs.ErrLegalRevisionEffectiveDate
	}
	draft, err := o.Drafts.SaveDraft(ctx, in)
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, draftEvent(models.AuditLegalDraftSaved, draft))
	return draft, nil
}

// DeleteProjectLegalDraft deletes the document's draft, scheduled or not.
func (o *Operations) DeleteProjectLegalDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) error {
	err := o.checkDrafter(ctx, projectID, kind)
	if err != nil {
		return err
	}
	deleted, err := o.Drafts.DeleteDraft(ctx, projectID, kind)
	if err != nil {
		return err
	}
	if !deleted {
		return &database.NotFoundError{Named: errs.ErrLegalDraftNotFound}
	}
	o.Audit.Observe(ctx, audit.Event{Action: models.AuditLegalDraftDeleted, ProjectID: &projectID, After: audit.Fields{"kind": kind}})
	return nil
}

// ScheduleProjectLegalDraft sets the day the draft is published on. That is
// publishing it, so the same people may, with the same confirmation, and
// they approve exactly the draft they read.
func (o *Operations) ScheduleProjectLegalDraft(ctx context.Context, in models.ScheduleLegalDraftInput) (*models.LegalDraft, error) {
	err := o.checkDrafter(ctx, in.ProjectID, in.Kind)
	if err != nil {
		return nil, err
	}
	day, err := time.ParseInLocation(time.DateOnly, in.PublishOn, models.Brasilia)
	if err != nil || !day.After(time.Now()) {
		return nil, errs.ErrInvalidLegalPublishDay
	}
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	var scheduled *models.LegalDraft
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		now, err := o.lockVersions(ctx, in.Kind, &in.ProjectID)
		if err != nil {
			return err
		}
		draft, err := o.Drafts.GetDraftForUpdate(ctx, in.ProjectID, in.Kind)
		if err != nil {
			return err
		}
		err = o.checkSchedule(ctx, in, draft, now, day)
		if err != nil {
			return err
		}
		scheduled, err = o.Drafts.ScheduleDraft(ctx, in.ProjectID, in.Kind, &day, &ident.Sub.ID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, draftEvent(models.AuditLegalDraftScheduled, scheduled))
	})
	if err != nil {
		return nil, err
	}
	return scheduled, nil
}

func (o *Operations) checkSchedule(ctx context.Context, in models.ScheduleLegalDraftInput, draft *models.LegalDraft, now versions, day time.Time) error {
	if draft.Hash != in.Hash {
		return errs.ErrLegalDraftChanged
	}
	err := o.checkPublisher(ctx, in.ProjectID, in.Kind, draft.Change)
	if err != nil {
		return err
	}
	if draft.Summary == "" || strings.TrimSpace(draft.Content) == "" {
		return errs.ErrLegalDocumentEmpty
	}
	err = checkEffectiveAt(draft.Change, draft.EffectiveAt, day)
	if err != nil {
		return err
	}
	err = now.allow(draft.Change, draft.Content)
	if err != nil || draft.Change != models.LegalMajor {
		return err
	}
	affected, err := o.Legal.CountActiveUsers(ctx, &in.ProjectID)
	if err != nil {
		return err
	}
	return confirmAffected(in.AffectedUsers, affected)
}

// UnscheduleProjectLegalDraft keeps the draft and drops its day. An admin may
// stop what the owner scheduled: nothing goes out by stopping.
func (o *Operations) UnscheduleProjectLegalDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDraft, error) {
	err := o.checkDrafter(ctx, projectID, kind)
	if err != nil {
		return nil, err
	}
	var draft *models.LegalDraft
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		before, err := o.Drafts.GetDraftForUpdate(ctx, projectID, kind)
		if err != nil {
			return err
		}
		draft = before
		if before.PublishAt == nil {
			return nil
		}
		draft, err = o.Drafts.ScheduleDraft(ctx, projectID, kind, nil, nil)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, draftEvent(models.AuditLegalDraftUnscheduled, before))
	})
	if err != nil {
		return nil, err
	}
	return draft, nil
}

// dropPublishedDraft deletes the draft once its text is published, by the
// daily run or by hand. A draft of something else stays.
func (o *Operations) dropPublishedDraft(ctx context.Context, doc *models.LegalDocument) error {
	draft, err := orNone(o.Drafts.GetDraftForUpdate(ctx, *doc.ProjectID, doc.Kind))
	if err != nil || draft == nil || draft.Content != doc.Content {
		return err
	}
	_, err = o.Drafts.DeleteDraft(ctx, *doc.ProjectID, doc.Kind)
	return err
}

// SendTestEmailArgs is the job that sends one person what a document's
// notice will look like. It names the draft: a queue message is too small
// for its text. A nil project is the platform's embedded document.
type SendTestEmailArgs struct {
	ActorID   uuid.UUID                `json:"actor_id"`
	ProjectID *uuid.UUID               `json:"project_id,omitempty"`
	Document  models.LegalDocumentKind `json:"document"`
}

func (SendTestEmailArgs) Kind() string { return "legal_test_email.send" }

// SendProjectLegalTestEmail sends the notice of the project's draft to the
// caller, and to nobody else.
func (o *Operations) SendProjectLegalTestEmail(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) error {
	_, err := o.GetProjectLegalDraft(ctx, projectID, kind)
	if err != nil {
		return err
	}
	return o.sendTestEmail(ctx, &projectID, kind)
}

// SendPlatformLegalTestEmail does the same with the document in the repo,
// draft or not, for platform admins.
func (o *Operations) SendPlatformLegalTestEmail(ctx context.Context, kind models.LegalDocumentKind) error {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return err
	}
	err = checkKind(kind, nil)
	if err != nil {
		return err
	}
	return o.sendTestEmail(ctx, nil, kind)
}

func (o *Operations) sendTestEmail(ctx context.Context, projectID *uuid.UUID, kind models.LegalDocumentKind) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}
	// An API key has no inbox of its own.
	if ident.Sub.Type != models.HumanActorType || ident.Cred.Type != models.TokenCredentialType {
		return errs.ErrHumanOnly
	}
	return o.Jobs.Enqueue(ctx, SendTestEmailArgs{ActorID: ident.Sub.ID, ProjectID: projectID, Document: kind})
}

// TestDocument is the version a test email shows: the draft, or the
// platform's embedded document, as if it were published now. It's not found
// when the draft is gone.
func (o *Operations) TestDocument(ctx context.Context, projectID *uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDocument, error) {
	if projectID == nil {
		docs, err := EmbeddedDocuments()
		if err != nil {
			return nil, err
		}
		for _, doc := range docs {
			if doc.Kind == kind {
				out := doc.toPublish(ctx, nil)
				if out.EffectiveAt.IsZero() {
					out.EffectiveAt = time.Now().Add(NoticePeriod)
				}
				return &out, nil
			}
		}
		return nil, errs.ErrInvalidLegalDocumentKind
	}
	draft, err := o.Drafts.GetDraft(ctx, *projectID, kind)
	if err != nil {
		return nil, err
	}
	now, err := o.readVersions(ctx, kind, projectID)
	if err != nil {
		return nil, err
	}
	doc := &models.LegalDocument{
		ProjectID: projectID, Kind: kind, Change: draft.Change, Summary: draft.Summary, Content: draft.Content,
		EffectiveAt: time.Now().Add(NoticePeriod),
	}
	if draft.EffectiveAt != nil {
		doc.EffectiveAt = *draft.EffectiveAt
	}
	// A revision is never announced. Its text is still worth a look, under
	// the number of a major.
	doc.Version = now.next(models.LegalMajor)
	return doc, nil
}
