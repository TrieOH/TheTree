package legal_documents

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/features/emails"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{
		jobs.Daily("legal_documents.daily", o.RunDaily),
		jobs.Daily("cleanup_legal_acceptances", o.ForgetOld),
		jobs.On("legal_notice.send", o.SendNotice),
		jobs.On("legal_test_email.send", o.SendTest),
	}
}

// ForgetOld applies the retention of deleted accounts' acceptances: the IP and
// user agent go first, the record later.
func (o *Operations) ForgetOld(ctx context.Context) error { return o.forgetOld(ctx, time.Now()) }

func (o *Operations) forgetOld(ctx context.Context, now time.Time) error {
	clientInfoBefore, recordBefore := RetentionCutoffs(now)
	deleted, err := o.DB.DeleteExpiredLegalAcceptances(ctx, &recordBefore)
	if err != nil {
		return err
	}
	cleared, err := o.DB.ForgetLegalAcceptanceClients(ctx, &clientInfoBefore)
	if err != nil {
		return err
	}
	if deleted > 0 || cleared > 0 {
		telemetry.Log().InfoContext(ctx, "applied the retention of legal acceptances",
			slog.Int64("deleted", deleted), slog.Int64("clients_cleared", cleared))
	}
	return nil
}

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

var noticeBackoff = jobs.Exponential(5*time.Minute, 4*time.Hour)

// SendNotice emails the recipients a notice still waits for. Each one is
// claimed, sent to and marked before the next, so running it twice at once,
// or again after a crash, reaches nobody a second time. The one exception is
// a crash between the mail server's answer and the mark.
func (o *Operations) SendNotice(ctx context.Context, args models.LegalNoticeJob) error {
	notice, err := o.DB.GetLegalNotice(ctx, db.GetLegalNoticeParams{DocumentID: args.DocumentID, Purpose: args.Purpose})
	if errors.Is(err, database.ErrNotFound) {
		return jobs.Permanent(err)
	}
	if err != nil || notice.FinishedAt != nil {
		return err
	}
	doc, err := o.noticeDocument(ctx, notice.DocumentID)
	if err != nil {
		return err
	}
	scope, err := o.legalScope(ctx, doc.ProjectID)
	if errors.Is(err, database.ErrNotFound) {
		// The project was deleted or paused, and its users with it.
		err = o.DB.SkipLegalNoticeRecipients(ctx, db.SkipLegalNoticeRecipientsParams{
			DocumentID: notice.DocumentID,
			Purpose:    notice.Purpose,
			Everyone:   true,
		})
		if err != nil {
			return err
		}
		return o.nextNotice(ctx, notice)
	}
	if err != nil {
		return err
	}
	err = o.sendNoticeBatch(ctx, notice, doc, scope)
	if err != nil {
		return err
	}
	return o.nextNotice(ctx, notice)
}

// noticeDocument is what a notice is about: the major's summary and effective
// date, with its newest text.
func (o *Operations) noticeDocument(ctx context.Context, documentID uuid.UUID) (*models.LegalDocument, error) {
	intro, err := o.DB.GetLegalDocumentByID(ctx, documentID)
	if err != nil {
		return nil, err
	}
	doc, err := o.DB.GetLegalMajorText(ctx, documentID)
	if err != nil {
		return nil, err
	}
	doc.Summary, doc.EffectiveAt = intro.Summary, intro.EffectiveAt
	return doc, nil
}

// legalScope is the project the document belongs to, or the platform.
func (o *Operations) legalScope(ctx context.Context, projectID *uuid.UUID) (emails.LegalScope, error) {
	if projectID == nil {
		return emails.LegalScope{Name: o.AppName, Domain: emails.DomainHost(o.AppURL)}, nil
	}
	project, err := o.DB.GetProjectByID(ctx, *projectID)
	if err != nil {
		return emails.LegalScope{}, err
	}
	scope := emails.LegalScope{Name: project.Name}
	if project.Domain != nil {
		scope.Domain = emails.DomainHost(*project.Domain)
	}
	return scope, nil
}

func (o *Operations) sendNoticeBatch(ctx context.Context, notice *models.LegalNotice, doc *models.LegalDocument, scope emails.LegalScope) error {
	data, err := emails.LegalData(scope, doc, notice.Purpose)
	if err != nil {
		return err
	}
	tpl, err := emails.ResolveTemplate(ctx, o.DB, doc.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	until := time.Now().Add(noticeRunTime)
	for range noticeBatch {
		if ctx.Err() != nil || time.Now().After(until) {
			return ctx.Err()
		}
		to, err := o.DB.ClaimLegalNoticeRecipient(ctx, db.ClaimLegalNoticeRecipientParams{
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
			err = o.Email.Send(ctx, email.Message{To: []string{to.Email}, Subject: subject, Body: body, HTML: true})
		}
		err = o.markNotice(ctx, notice, to, err)
		if err != nil {
			return err
		}
	}
	return nil
}

// markNotice records what came of sending to one recipient. It outlives the job's
// own deadline: an email that left must not go again.
func (o *Operations) markNotice(ctx context.Context, notice *models.LegalNotice, to *models.LegalNoticeRecipient, sendErr error) error {
	ctx = context.WithoutCancel(ctx)
	if sendErr == nil {
		return o.DB.MarkLegalNoticeSent(ctx, db.MarkLegalNoticeSentParams{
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
	return o.DB.MarkLegalNoticeAttemptFailed(ctx, db.MarkLegalNoticeAttemptFailedParams{
		DocumentID:    notice.DocumentID,
		Purpose:       notice.Purpose,
		ActorID:       to.ActorID,
		GiveUp:        giveUp,
		NextAttemptAt: next,
	})
}

// nextNotice queues the job again for whoever is left, when their turn comes, or
// closes the notice.
func (o *Operations) nextNotice(ctx context.Context, notice *models.LegalNotice) error {
	err := o.DB.SkipLegalNoticeRecipients(ctx, db.SkipLegalNoticeRecipientsParams{
		DocumentID: notice.DocumentID,
		Purpose:    notice.Purpose,
		Everyone:   false,
	})
	if err != nil {
		return err
	}
	left, err := o.DB.GetLegalNoticeProgress(ctx, db.GetLegalNoticeProgressParams{DocumentID: notice.DocumentID, Purpose: notice.Purpose})
	if err != nil {
		return err
	}
	if left.Pending == 0 {
		return o.CloseNotice(ctx, notice, left.Failed)
	}
	wait := min(max(time.Until(left.NextAttemptAt), 0), jobs.MaxDelay)
	return o.Queue.LegalNoticeSend(ctx, models.LegalNoticeJob{DocumentID: notice.DocumentID, Purpose: notice.Purpose}, jobs.After(wait))
}

// SendTest emails one person the notice of a draft, or of the platform's
// embedded document, marked as a test.
func (o *Operations) SendTest(ctx context.Context, args models.LegalTestEmail) error {
	actor, err := o.DB.GetActorByID(ctx, args.ActorID)
	if err != nil {
		return gone(err)
	}
	if actor.Email == nil {
		return nil
	}
	doc, err := o.TestDocument(ctx, args.ProjectID, args.Document)
	if err != nil {
		return gone(err)
	}
	scope, err := o.legalScope(ctx, args.ProjectID)
	if err != nil {
		return gone(err)
	}
	data, err := emails.LegalData(scope, doc, models.LegalAnnouncement)
	if err != nil {
		return err
	}
	data.Email = *actor.Email
	tpl, err := emails.ResolveTemplate(ctx, o.DB, args.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	subject, body, err := emails.Render(tpl, data)
	if err != nil {
		return err
	}
	subject, body = emails.MarkAsTest(subject, body)
	return o.Email.Send(ctx, email.Message{To: []string{*actor.Email}, Subject: subject, Body: body, HTML: true})
}

// gone makes a missing row final: the draft was deleted since, and there is
// nothing left to test.
func gone(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return jobs.Permanent(err)
	}
	return err
}
