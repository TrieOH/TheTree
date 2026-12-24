package legal_documents

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"time"
	"uuid"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/telemetry"
)

// ReminderDays is how many days before a major takes effect the people who
// haven't accepted it are reminded.
const ReminderDays = 5

// daySlack lets the daily job, which runs right when a day starts in
// Brasília, count that day even if this machine's clock is a little behind.
const daySlack = time.Hour

func startOfDay(t time.Time) time.Time {
	y, m, d := t.In(models.Brasilia).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, models.Brasilia)
}

// SendNoticeArgs is the job that sends a notice's emails. The recipients are
// rows written with the version, so the job may be lost, late or repeated:
// it only sends what is still missing.
type SendNoticeArgs struct {
	DocumentID uuid.UUID                 `json:"document_id"`
	Purpose    models.LegalNoticePurpose `json:"purpose"`
}

func (SendNoticeArgs) Kind() string { return "legal_notice.send" }

// emailed reports whether a major is announced by email too. The platform's
// first documents aren't: everybody has an account already, and a reminder
// follows for who doesn't accept.
func emailed(doc *models.LegalDocument) bool {
	return doc.ProjectID != nil || doc.Version.Major > 1
}

// announce tells every active person of the scope about a major, in the
// transaction that publishes it, and returns how many they are. A nil
// project is the platform. The project agreement is for the owners of
// projects only.
func (o *Operations) announce(ctx context.Context, doc *models.LegalDocument, project *models.Project, publisher *uuid.UUID) (int, error) {
	n, err := notification(models.NotificationLegalPublished, models.NotificationCategoryAction, doc, project, nil)
	if err != nil {
		return 0, err
	}
	var reached int
	if doc.Kind == models.LegalProjectAgreement {
		// Only owners it isn't accepted for already: the migration accepted
		// the first major for the projects that were here before it.
		reached, err = o.notifyProjectOwners(ctx, &doc.Version.Major, n)
	} else {
		reached, err = o.notifyScope(ctx, doc.ProjectID, n)
	}
	if err != nil || !emailed(doc) {
		return reached, err
	}
	return reached, o.createNotice(ctx, models.LegalNotice{DocumentID: doc.ID, Purpose: models.LegalAnnouncement, PublisherID: publisher})
}

// announceWithdrawal closes the notifications of the withdrawn versions and
// says the major is gone, in the caller's transaction. Emails not sent yet
// never go out: the job skips a withdrawn major.
func (o *Operations) announceWithdrawal(ctx context.Context, doc *models.LegalDocument, project *models.Project, withdrawn []uuid.UUID) error {
	for _, id := range withdrawn {
		err := o.DB.ResolveNotificationsByReference(ctx, sqlc.ResolveNotificationsByReferenceParams{
			Kind:        models.NotificationLegalPublished,
			ReferenceID: &id,
			Status:      "withdrawn",
		})
		if err != nil {
			return err
		}
	}
	n, err := notification(models.NotificationLegalWithdrawn, models.NotificationCategoryInfo, doc, project, nil)
	if err != nil {
		return err
	}
	if doc.Kind == models.LegalProjectAgreement {
		_, err = o.notifyProjectOwners(ctx, nil, n)
		return err
	}
	_, err = o.notifyScope(ctx, doc.ProjectID, n)
	return err
}

// notifyScope puts n in front of every active person of the scope, and
// returns how many.
func (o *Operations) notifyScope(ctx context.Context, projectID *uuid.UUID, n models.Notification) (int, error) {
	reached, err := o.DB.NotifyActiveHumans(ctx, sqlc.NotifyActiveHumansParams{
		ProjectID: projectID, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return int(reached), err
}

// notifyProjectOwners is notifyScope for the owners of active projects. With
// belowMajor, only those with a project that major isn't accepted for.
func (o *Operations) notifyProjectOwners(ctx context.Context, belowMajor *int, n models.Notification) (int, error) {
	reached, err := o.DB.NotifyProjectOwners(ctx, sqlc.NotifyProjectOwnersParams{
		BelowMajor: belowMajor, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return int(reached), err
}

// notifyActor is notifyScope for one person, if that account is active.
func (o *Operations) notifyActor(ctx context.Context, actorID uuid.UUID, n models.Notification) error {
	_, err := o.DB.NotifyActiveHuman(ctx, sqlc.NotifyActiveHumanParams{
		ActorID: actorID, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return err
}

// createNotice stores an email and its recipients, in the caller's
// transaction. A major that already had that notice keeps it.
func (o *Operations) createNotice(ctx context.Context, notice models.LegalNotice) error {
	created, err := o.DB.InsertLegalNotice(ctx, sqlc.InsertLegalNoticeParams{
		DocumentID: notice.DocumentID, Purpose: notice.Purpose, PublisherID: notice.PublisherID,
	})
	if err != nil || created == 0 {
		return err
	}
	if notice.Purpose == models.LegalReminder {
		_, err = o.DB.AddReminderRecipients(ctx, notice.DocumentID)
	} else {
		_, err = o.DB.AddAnnouncementRecipients(ctx, notice.DocumentID)
	}
	return err
}

// notification is an in-app notification about a version. ActorID is left to
// the caller.
func notification(kind string, category models.NotificationCategory, doc *models.LegalDocument, project *models.Project, more map[string]any) (models.Notification, error) {
	fields := map[string]any{
		"document":     doc.Kind,
		"version":      doc.Version,
		"summary":      doc.Summary,
		"effective_at": doc.EffectiveAt,
		"project_id":   doc.ProjectID,
	}
	if project != nil {
		fields["project_name"] = project.Name
	}
	maps.Copy(fields, more)
	payload, err := json.Marshal(fields)
	return models.Notification{Kind: kind, Category: category, Payload: payload, ReferenceID: &doc.ID}, err
}

// sendNotice queues the job of a notice that already committed. If it can't,
// the daily run picks the notice up.
func (o *Operations) sendNotice(ctx context.Context, documentID uuid.UUID, purpose models.LegalNoticePurpose) {
	err := o.Jobs.Enqueue(ctx, SendNoticeArgs{DocumentID: documentID, Purpose: purpose})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not queue a legal notice; the daily run will",
			slog.String("document_id", documentID.String()), slog.String("purpose", string(purpose)), telemetry.Err(err))
	}
}

// CloseNotice ends a notice nobody is waiting for any more, and tells its
// publisher, once and in-app, when some people couldn't be reached.
func (o *Operations) CloseNotice(ctx context.Context, notice *models.LegalNotice, failed int) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		// Only the first to close it finds it open.
		closed, err := o.DB.FinishLegalNotice(ctx, sqlc.FinishLegalNoticeParams{DocumentID: notice.DocumentID, Purpose: notice.Purpose})
		if err != nil || closed == 0 || failed == 0 {
			return err
		}
		doc, err := o.DB.GetLegalDocumentByID(ctx, notice.DocumentID)
		if err != nil {
			return err
		}
		n, err := notification(models.NotificationLegalNoticeFailed, models.NotificationCategoryAlert, doc, nil,
			map[string]any{"purpose": notice.Purpose, "failed": failed})
		if err != nil {
			return err
		}
		if notice.PublisherID == nil {
			_, err = o.DB.NotifySuperAdmins(ctx, sqlc.NotifySuperAdminsParams{
				Kind:        n.Kind,
				Category:    string(n.Category),
				Payload:     n.Payload,
				ReferenceID: *n.ReferenceID,
			})
			return err
		}
		return o.notifyActor(ctx, *notice.PublisherID, n)
	})
}

// RunDaily publishes the drafts whose day came, writes the reminders that
// are due, and queues every notice that still has somebody waiting. One
// failure doesn't stop the rest, and running it again repeats nothing.
func (o *Operations) RunDaily(ctx context.Context) error {
	ctx = audit.AsSystem(ctx)
	return errors.Join(o.publishDueDrafts(ctx), o.remind(ctx), o.resumeNotices(ctx))
}

func (o *Operations) publishDueDrafts(ctx context.Context) error {
	until := time.Now().Add(daySlack)
	due, err := o.DB.ListDueLegalDrafts(ctx, &until)
	if err != nil {
		return err
	}
	var failures []error
	for _, draft := range due {
		failures = append(failures, o.publishDraft(ctx, draft.ProjectID, draft.Kind, until))
	}
	return errors.Join(failures...)
}

func (o *Operations) publishDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind, until time.Time) error {
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return err
	}
	var published *models.LegalDocument
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.LockLegalPublishing(ctx, sqlc.LockLegalPublishingParams{Kind: string(kind), ProjectID: &projectID})
		if err != nil {
			return err
		}
		// It may have been published, edited or deleted since it was listed.
		draft, err := orNone(o.DB.GetLegalDraftForUpdate(ctx, sqlc.GetLegalDraftForUpdateParams{ProjectID: projectID, Kind: kind}))
		if err != nil || draft == nil || draft.PublishAt == nil || draft.PublishAt.After(until) {
			return err
		}
		err = o.checkScheduler(ctx, draft)
		if err == nil {
			published, _, err = o.publishNext(ctx, project, scheduledVersion(draft), publication{publisher: draft.ScheduledBy, scheduledBy: draft.ScheduledBy})
		}
		if reason := refusal(err); reason != "" {
			return o.refuseDraft(ctx, project, draft, reason)
		}
		return err
	})
	if err != nil || published == nil {
		return err
	}
	o.purgeLater(ctx, cachetags.LegalDocument(&projectID, kind))
	o.Verification.Refresh(ctx, projectID)
	return nil
}

// scheduledVersion is the version a draft becomes. A run that comes late
// moves the effective date rather than shorten the notice.
func scheduledVersion(draft *models.LegalDraft) models.LegalDocument {
	next := models.LegalDocument{Kind: draft.Kind, Change: draft.Change, Summary: draft.Summary, Content: draft.Content}
	if draft.EffectiveAt != nil {
		next.EffectiveAt = *draft.EffectiveAt
		if earliest := time.Now().Add(NoticePeriod); next.EffectiveAt.Before(earliest) {
			next.EffectiveAt = earliest
		}
	}
	return next
}

// checkScheduler checks that whoever scheduled the draft could still publish
// it today.
func (o *Operations) checkScheduler(ctx context.Context, draft *models.LegalDraft) error {
	if draft.ScheduledBy == nil {
		return libauthz.ErrInsufficientRole
	}
	ctx = models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: *draft.ScheduledBy, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
	return o.checkPublisher(ctx, draft.ProjectID, draft.Kind, draft.Change)
}

// refusal names why a scheduled draft can't be published, and is empty for
// any other error, which is worth trying again.
func refusal(err error) string {
	switch {
	case errors.Is(err, libauthz.ErrInsufficientRole):
		return "not_allowed"
	case errors.Is(err, errs.ErrLegalDocumentUnchanged):
		return "unchanged"
	case errors.Is(err, errs.ErrFirstLegalVersionNotMajor):
		return "not_major"
	}
	return ""
}

// refuseDraft takes the draft off its schedule and tells the project's owner.
func (o *Operations) refuseDraft(ctx context.Context, project *models.Project, draft *models.LegalDraft, reason string) error {
	_, err := o.DB.SetLegalDraftSchedule(ctx, sqlc.SetLegalDraftScheduleParams{ProjectID: draft.ProjectID, Kind: draft.Kind})
	if err != nil {
		return err
	}
	err = o.Audit.Record(ctx, draftEvent(models.AuditLegalDraftUnscheduled, draft))
	if err != nil {
		return err
	}
	owner, err := o.Authz.ProjectOwner(ctx, project)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]any{
		"document": draft.Kind, "project_id": project.ID, "project_name": project.Name, "publish_on": draft.PublishOn, "reason": reason,
	})
	if err != nil {
		return err
	}
	return o.notifyActor(ctx, owner, models.Notification{
		Kind: models.NotificationLegalUnscheduled, Category: models.NotificationCategoryAlert, Payload: payload, ReferenceID: &project.ID,
	})
}

// remind writes the reminder of every major that takes effect within
// ReminderDays.
func (o *Operations) remind(ctx context.Context) error {
	before := startOfDay(time.Now().Add(daySlack)).AddDate(0, 0, ReminderDays+1)
	due, err := o.DB.ListLegalMajorsToRemind(ctx, before)
	if err != nil {
		return err
	}
	var failures []error
	for _, id := range due {
		failures = append(failures, o.Tx.WithinTx(ctx, func(ctx context.Context) error {
			return o.createNotice(ctx, models.LegalNotice{DocumentID: id, Purpose: models.LegalReminder})
		}))
	}
	return errors.Join(failures...)
}

func (o *Operations) resumeNotices(ctx context.Context) error {
	unfinished, err := o.DB.ListUnfinishedLegalNotices(ctx)
	if err != nil {
		return err
	}
	for _, notice := range unfinished {
		o.sendNotice(ctx, notice.DocumentID, notice.Purpose)
	}
	return nil
}
