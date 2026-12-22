package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"IdentityX/internal/emails"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// LegalDailyArgs publishes scheduled drafts, writes the reminders that are
// due, and resumes unfinished notices.
type LegalDailyArgs struct{}

func (LegalDailyArgs) Kind() string { return "legal_documents.daily" }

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

// LegalMailer renders and sends the emails about legal documents.
type LegalMailer struct {
	ops       *legal_documents.Operations
	queue     ports.LegalNoticeQueue
	projects  LegalProjects
	actors    LegalActors
	templates emails.TemplateStore
	email     email.Sender
	jobs      libjobs.DelayedEnqueuer
	platform  emails.LegalScope
}

// LegalProjects and LegalActors are what the mailer reads of each.
type LegalProjects interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error)
}

type LegalActors interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.Actor, error)
}

type LegalMailerDeps struct {
	Ops       *legal_documents.Operations
	Queue     ports.LegalNoticeQueue
	Projects  LegalProjects
	Actors    LegalActors
	Templates emails.TemplateStore
	Email     email.Sender
	Jobs      libjobs.DelayedEnqueuer
	// AppName and AppURL name the platform on its own documents' notices.
	AppName string
	AppURL  string
}

func NewLegalMailer(d LegalMailerDeps) *LegalMailer {
	return &LegalMailer{
		ops: d.Ops, queue: d.Queue, projects: d.Projects, actors: d.Actors, templates: d.Templates, email: d.Email, jobs: d.Jobs,
		platform: emails.LegalScope{Name: d.AppName, Domain: emails.DomainHost(d.AppURL)},
	}
}

func (m *LegalMailer) RunDaily(ctx context.Context, _ LegalDailyArgs) error {
	return m.ops.RunDaily(ctx)
}

// SendNotice emails the recipients a notice still waits for. Each one is
// claimed, sent to and marked before the next, so running it twice at once,
// or again after a crash, reaches nobody a second time. The one exception is
// a crash between the mail server's answer and the mark.
func (m *LegalMailer) SendNotice(ctx context.Context, args legal_documents.SendNoticeArgs) error {
	notice, err := m.queue.GetNotice(ctx, args.DocumentID, args.Purpose)
	if errors.Is(err, database.ErrNotFound) {
		return libjobs.Permanent(err)
	}
	if err != nil || notice.FinishedAt != nil {
		return err
	}
	doc, err := m.queue.GetNoticeDocument(ctx, notice.DocumentID)
	if err != nil {
		return err
	}
	scope, err := m.scope(ctx, doc.ProjectID)
	if errors.Is(err, database.ErrNotFound) {
		// The project was deleted or paused, and its users with it.
		err = m.queue.Skip(ctx, notice, true)
		if err != nil {
			return err
		}
		return m.next(ctx, notice)
	}
	if err != nil {
		return err
	}
	err = m.sendBatch(ctx, notice, doc, scope)
	if err != nil {
		return err
	}
	return m.next(ctx, notice)
}

// scope is the project the document belongs to, or the platform.
func (m *LegalMailer) scope(ctx context.Context, projectID *uuid.UUID) (emails.LegalScope, error) {
	if projectID == nil {
		return m.platform, nil
	}
	project, err := m.projects.GetByID(ctx, *projectID)
	if err != nil {
		return emails.LegalScope{}, err
	}
	scope := emails.LegalScope{Name: project.Name}
	if project.Domain != nil {
		scope.Domain = emails.DomainHost(*project.Domain)
	}
	return scope, nil
}

func (m *LegalMailer) sendBatch(ctx context.Context, notice *models.LegalNotice, doc *models.LegalDocument, scope emails.LegalScope) error {
	data, err := emails.LegalData(scope, doc, notice.Purpose)
	if err != nil {
		return err
	}
	tpl, err := emails.ResolveTemplate(ctx, m.templates, doc.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	until := time.Now().Add(noticeRunTime)
	for range noticeBatch {
		if ctx.Err() != nil || time.Now().After(until) {
			return ctx.Err()
		}
		to, err := m.queue.Claim(ctx, notice, noticeLease)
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
			err = m.email.Send(ctx, email.Message{To: []string{to.Email}, Subject: subject, Body: body, HTML: true})
		}
		err = m.mark(ctx, notice, to, err)
		if err != nil {
			return err
		}
	}
	return nil
}

// mark records what came of sending to one recipient. It outlives the job's
// own deadline: an email that left must not go again.
func (m *LegalMailer) mark(ctx context.Context, notice *models.LegalNotice, to *models.LegalNoticeRecipient, sendErr error) error {
	ctx = context.WithoutCancel(ctx)
	if sendErr == nil {
		return m.queue.MarkSent(ctx, notice, to.ActorID)
	}
	var next *time.Time
	if to.Attempts < noticeAttempts {
		next = new(time.Now().Add(noticeBackoff(to.Attempts)))
	}
	telemetry.Log().ErrorContext(ctx, "failed to send a legal notice",
		slog.String("document_id", notice.DocumentID.String()),
		slog.String("purpose", string(notice.Purpose)),
		slog.String("actor_id", to.ActorID.String()),
		slog.Int("attempt", to.Attempts),
		slog.Bool("given_up", next == nil),
		telemetry.Err(sendErr),
	)
	return m.queue.MarkAttemptFailed(ctx, notice, to.ActorID, next)
}

// next queues the job again for whoever is left, when their turn comes, or
// closes the notice.
func (m *LegalMailer) next(ctx context.Context, notice *models.LegalNotice) error {
	err := m.queue.Skip(ctx, notice, false)
	if err != nil {
		return err
	}
	left, err := m.queue.Progress(ctx, notice)
	if err != nil {
		return err
	}
	if left.Pending == 0 {
		return m.ops.CloseNotice(ctx, notice, left.Failed)
	}
	wait := min(max(time.Until(left.NextAttemptAt), 0), libjobs.MaxDelay)
	return m.jobs.EnqueueAfter(ctx, legal_documents.SendNoticeArgs{DocumentID: notice.DocumentID, Purpose: notice.Purpose}, wait)
}

// SendTest emails one person the notice of a draft, or of the platform's
// embedded document, marked as a test.
func (m *LegalMailer) SendTest(ctx context.Context, args legal_documents.SendTestEmailArgs) error {
	actor, err := m.actors.GetByID(ctx, args.ActorID)
	if err != nil {
		return gone(err)
	}
	if actor.Email == nil {
		return nil
	}
	doc, err := m.ops.TestDocument(ctx, args.ProjectID, args.Document)
	if err != nil {
		return gone(err)
	}
	scope, err := m.scope(ctx, args.ProjectID)
	if err != nil {
		return gone(err)
	}
	data, err := emails.LegalData(scope, doc, models.LegalAnnouncement)
	if err != nil {
		return err
	}
	data.Email = *actor.Email
	tpl, err := emails.ResolveTemplate(ctx, m.templates, args.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	subject, body, err := emails.Render(tpl, data)
	if err != nil {
		return err
	}
	subject, body = emails.MarkAsTest(subject, body)
	return m.email.Send(ctx, email.Message{To: []string{*actor.Email}, Subject: subject, Body: body, HTML: true})
}

// gone makes a missing row final: the draft was deleted since, and there is
// nothing left to test.
func gone(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return libjobs.Permanent(err)
	}
	return err
}
