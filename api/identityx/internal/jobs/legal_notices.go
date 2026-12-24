package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"IdentityX/internal/emails"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// How a notice goes out. A run sends a batch and queues the next one, so no
// delivery of the job lasts long.
const (
	noticeBatch   = 50
	noticeRunTime = time.Minute
	// noticeLease is how long a recipient belongs to the worker sending to
	// it. After that the worker is taken for dead and another one tries.
	noticeLease = 10 * time.Minute
	// noticeAttempts, with noticeBackoff, is about nine hours of trying.
	noticeAttempts = 8
)

var noticeBackoff = libjobs.Exponential(5*time.Minute, 4*time.Hour)

// sendLegalNotice emails the recipients a notice still waits for. Each one is
// claimed, sent to and marked before the next, so running it twice at once,
// or again after a crash, reaches nobody a second time. The one exception is
// a crash between the mail server's answer and the mark.
func (d Deps) sendLegalNotice(ctx context.Context, args legal_documents.SendNoticeArgs) error {
	notice, err := d.DB.GetLegalNotice(ctx, sqlc.GetLegalNoticeParams{DocumentID: args.DocumentID, Purpose: args.Purpose})
	if errors.Is(err, database.ErrNotFound) {
		return libjobs.Permanent(err)
	}
	if err != nil || notice.FinishedAt != nil {
		return err
	}
	doc, err := d.noticeDocument(ctx, notice.DocumentID)
	if err != nil {
		return err
	}
	scope, err := d.legalScope(ctx, doc.ProjectID)
	if errors.Is(err, database.ErrNotFound) {
		// The project was deleted or paused, and its users with it.
		err = d.DB.SkipLegalNoticeRecipients(ctx, sqlc.SkipLegalNoticeRecipientsParams{
			DocumentID: notice.DocumentID,
			Purpose:    notice.Purpose,
			Everyone:   true,
		})
		if err != nil {
			return err
		}
		return d.nextNotice(ctx, notice)
	}
	if err != nil {
		return err
	}
	err = d.sendNoticeBatch(ctx, notice, doc, scope)
	if err != nil {
		return err
	}
	return d.nextNotice(ctx, notice)
}

// noticeDocument is what a notice is about: the major's summary and effective
// date, with its newest text.
func (d Deps) noticeDocument(ctx context.Context, documentID uuid.UUID) (*models.LegalDocument, error) {
	intro, err := d.DB.GetLegalDocumentByID(ctx, documentID)
	if err != nil {
		return nil, err
	}
	doc, err := d.DB.GetLegalMajorText(ctx, documentID)
	if err != nil {
		return nil, err
	}
	doc.Summary, doc.EffectiveAt = intro.Summary, intro.EffectiveAt
	return doc, nil
}

// legalScope is the project the document belongs to, or the platform.
func (d Deps) legalScope(ctx context.Context, projectID *uuid.UUID) (emails.LegalScope, error) {
	if projectID == nil {
		return emails.LegalScope{Name: d.AppName, Domain: emails.DomainHost(d.AppURL)}, nil
	}
	project, err := d.DB.GetProjectByID(ctx, *projectID)
	if err != nil {
		return emails.LegalScope{}, err
	}
	scope := emails.LegalScope{Name: project.Name}
	if project.Domain != nil {
		scope.Domain = emails.DomainHost(*project.Domain)
	}
	return scope, nil
}

func (d Deps) sendNoticeBatch(ctx context.Context, notice *models.LegalNotice, doc *models.LegalDocument, scope emails.LegalScope) error {
	data, err := emails.LegalData(scope, doc, notice.Purpose)
	if err != nil {
		return err
	}
	tpl, err := emails.ResolveTemplate(ctx, d.DB, doc.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	until := time.Now().Add(noticeRunTime)
	for range noticeBatch {
		if ctx.Err() != nil || time.Now().After(until) {
			return ctx.Err()
		}
		to, err := d.DB.ClaimLegalNoticeRecipient(ctx, sqlc.ClaimLegalNoticeRecipientParams{
			DocumentID: notice.DocumentID,
			Purpose:    notice.Purpose,
			LeaseUntil: time.Now().Add(noticeLease),
		})
		if err != nil || to == nil {
			return err
		}
		data.Email = to.Email
		subject, body, err := emails.Render(tpl, data)
		if err == nil {
			if notice.Purpose == models.LegalReminder && tpl.Source == emails.SourceOverride {
				// A project's own template may not know about reminders.
				subject = "Reminder: " + subject
			}
			err = d.Email.Send(ctx, email.Message{To: []string{to.Email}, Subject: subject, Body: body, HTML: true})
		}
		err = d.markNotice(ctx, notice, to, err)
		if err != nil {
			return err
		}
	}
	return nil
}

// markNotice records what came of sending to one recipient. It outlives the job's
// own deadline: an email that left must not go again.
func (d Deps) markNotice(ctx context.Context, notice *models.LegalNotice, to *models.LegalNoticeRecipient, sendErr error) error {
	ctx = context.WithoutCancel(ctx)
	if sendErr == nil {
		return d.DB.MarkLegalNoticeSent(ctx, sqlc.MarkLegalNoticeSentParams{
			DocumentID: notice.DocumentID,
			Purpose:    notice.Purpose,
			ActorID:    to.ActorID,
		})
	}
	next, giveUp := time.Now(), to.Attempts >= noticeAttempts
	if !giveUp {
		next = next.Add(noticeBackoff(to.Attempts))
	}
	telemetry.Log().ErrorContext(ctx, "failed to send a legal notice",
		slog.String("document_id", notice.DocumentID.String()),
		slog.String("purpose", string(notice.Purpose)),
		slog.String("actor_id", to.ActorID.String()),
		slog.Int("attempt", to.Attempts),
		slog.Bool("given_up", giveUp),
		telemetry.Err(sendErr),
	)
	return d.DB.MarkLegalNoticeAttemptFailed(ctx, sqlc.MarkLegalNoticeAttemptFailedParams{
		DocumentID:    notice.DocumentID,
		Purpose:       notice.Purpose,
		ActorID:       to.ActorID,
		GiveUp:        giveUp,
		NextAttemptAt: next,
	})
}

// nextNotice queues the job again for whoever is left, when their turn comes, or
// closes the notice.
func (d Deps) nextNotice(ctx context.Context, notice *models.LegalNotice) error {
	err := d.DB.SkipLegalNoticeRecipients(ctx, sqlc.SkipLegalNoticeRecipientsParams{
		DocumentID: notice.DocumentID,
		Purpose:    notice.Purpose,
		Everyone:   false,
	})
	if err != nil {
		return err
	}
	left, err := d.DB.GetLegalNoticeProgress(ctx, sqlc.GetLegalNoticeProgressParams{DocumentID: notice.DocumentID, Purpose: notice.Purpose})
	if err != nil {
		return err
	}
	if left.Pending == 0 {
		return d.Legal.CloseNotice(ctx, notice, left.Failed)
	}
	wait := min(max(time.Until(left.NextAttemptAt), 0), libjobs.MaxDelay)
	return d.Jobs.EnqueueAfter(ctx, legal_documents.SendNoticeArgs{DocumentID: notice.DocumentID, Purpose: notice.Purpose}, wait)
}

// sendLegalTest emails one person the notice of a draft, or of the platform's
// embedded document, marked as a test.
func (d Deps) sendLegalTest(ctx context.Context, args legal_documents.SendTestEmailArgs) error {
	actor, err := d.DB.GetActorByID(ctx, args.ActorID)
	if err != nil {
		return gone(err)
	}
	if actor.Email == nil {
		return nil
	}
	doc, err := d.Legal.TestDocument(ctx, args.ProjectID, args.Document)
	if err != nil {
		return gone(err)
	}
	scope, err := d.legalScope(ctx, args.ProjectID)
	if err != nil {
		return gone(err)
	}
	data, err := emails.LegalData(scope, doc, models.LegalAnnouncement)
	if err != nil {
		return err
	}
	data.Email = *actor.Email
	tpl, err := emails.ResolveTemplate(ctx, d.DB, args.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	subject, body, err := emails.Render(tpl, data)
	if err != nil {
		return err
	}
	subject, body = emails.MarkAsTest(subject, body)
	return d.Email.Send(ctx, email.Message{To: []string{*actor.Email}, Subject: subject, Body: body, HTML: true})
}

// gone makes a missing row final: the draft was deleted since, and there is
// nothing left to test.
func gone(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return libjobs.Permanent(err)
	}
	return err
}
