package emails

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"IdentityX/gen/jobs"
	"IdentityX/internal/features/sessions"
	"IdentityX/models"
)

// Sender dispatches verify, password-reset, and dual-confirmation email-change
// jobs. For verify/reset it mints the single-use action token through
// ActionTokenManager before enqueueing.
type Sender struct {
	actionTokens *sessions.ActionTokenManager
	appURL       string
	appName      string
	queue        *jobs.Queue
}

func NewSender(actionTokens *sessions.ActionTokenManager, appURL, appName string, queue *jobs.Queue) *Sender {
	return &Sender{
		actionTokens: actionTokens,
		appURL:       appURL,
		appName:      appName,
		queue:        queue,
	}
}

// SendVerify enqueues a verification email for the actor. project nil means
// a platform-level account (links point at APP_URL).
func (s *Sender) SendVerify(ctx context.Context, actor *models.Actor, project *models.Project) error {
	return s.send(ctx, models.VerifyEmailTemplateKind, models.EmailVerifyActionTokenPurpose, actor, project)
}

// SendReset enqueues a password-reset email for the actor.
func (s *Sender) SendReset(ctx context.Context, actor *models.Actor, project *models.Project) error {
	return s.send(ctx, models.ResetEmailTemplateKind, models.PasswordResetActionTokenPurpose, actor, project)
}

// SendEmailChange enqueues the two dual-confirmation emails (one to the
// actor's current email and one to newEmail) for an email-change request.
func (s *Sender) SendEmailChange(ctx context.Context, actor *models.Actor, project *models.Project, newEmail, oldRawToken, newRawToken string) error {
	if actor.Email == nil {
		return fmt.Errorf("cannot send email_change email for actor %s: no email address", actor.ID)
	}

	baseDomain, appName, err := s.resolveBase("email_change", project)
	if err != nil {
		return err
	}

	expiryHours := int(models.EmailChangeTTL.Hours())
	err = s.queue.EmailChangeSend(ctx, models.EmailChangeEmail{
		Target:      models.EmailChangeTargetOld,
		ToEmail:     *actor.Email,
		OldEmail:    *actor.Email,
		NewEmail:    newEmail,
		Token:       oldRawToken,
		BaseDomain:  baseDomain,
		AppName:     appName,
		ExpiryHours: expiryHours,
	})
	if err != nil {
		return err
	}
	return s.queue.EmailChangeSend(ctx, models.EmailChangeEmail{
		Target:      models.EmailChangeTargetNew,
		ToEmail:     newEmail,
		OldEmail:    *actor.Email,
		NewEmail:    newEmail,
		Token:       newRawToken,
		BaseDomain:  baseDomain,
		AppName:     appName,
		ExpiryHours: expiryHours,
	})
}

func (s *Sender) send(
	ctx context.Context,
	kind models.EmailTemplateKind,
	purpose models.ActionTokenPurpose,
	actor *models.Actor,
	project *models.Project,
) error {
	if actor.Email == nil {
		return fmt.Errorf("cannot send %s email for actor %s: no email address", kind, actor.ID)
	}

	baseDomain, projectName, err := s.resolveBase(string(kind), project)
	if err != nil {
		return err
	}

	projectID := s.jobProjectID(actor, project)
	token, ttl, err := s.actionTokens.Mint(ctx, purpose, actor.ID, projectID)
	if err != nil {
		return err
	}

	return s.queue.AuthEmailSend(ctx, models.AuthEmail{
		TemplateKind: string(kind),
		Token:        token,
		ToEmail:      *actor.Email,
		ProjectID:    projectID,
		ProjectName:  projectName,
		BaseDomain:   baseDomain,
		Expiry:       int(ttl.Minutes()),
	})
}

// jobProjectID prefers the resolved project: a project-scoped actor always
// carries project_id, but the project is the authority when present.
func (s *Sender) jobProjectID(actor *models.Actor, project *models.Project) *uuid.UUID {
	if project != nil {
		return &project.ID
	}
	return actor.ProjectID
}

// resolveBase picks the link base: the project's domain for project
// actors, APP_URL for platform actors. A project without a domain is a
// misconfigured tenant — fail loudly rather than mail broken links.
func (s *Sender) resolveBase(kind string, project *models.Project) (baseDomain, projectName string, err error) {
	if project == nil {
		return s.appURL, s.appName, nil
	}
	if project.Domain == nil {
		return "", "", fmt.Errorf(
			"cannot send %s email for project %s: no domain configured",
			kind, project.ID,
		)
	}
	domain := *project.Domain
	if !strings.Contains(domain, "://") {
		domain = "https://" + domain
	}
	return domain, project.Name, nil
}
