package emails

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"IdentityX/internal/tokens"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/jobs"
)

// Enqueuer is the background-work seam the Sender depends on: the
// in-process runner and the HTTP carrier both satisfy it, and tests mock it.
type Enqueuer = jobs.Enqueuer

// Sender dispatches verify/reset emails: it mints the single-use action
// token through the ActionTokenManager and enqueues the async email job
// carrying it. Construction happens once at startup; the TTLs and HMAC
// secret live in the ActionTokenManager, so the Sender only knows where
// links point and how to enqueue.
type Sender struct {
	actionTokens *tokens.ActionTokenManager
	appURL       string
	appName      string
	enqueuer     Enqueuer
}

func NewSender(actionTokens *tokens.ActionTokenManager, appURL, appName string, enqueuer Enqueuer) *Sender {
	return &Sender{
		actionTokens: actionTokens,
		appURL:       appURL,
		appName:      appName,
		enqueuer:     enqueuer,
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

	baseDomain, appName, err := s.resolveBase(ctx, "email_change", project)
	if err != nil {
		return err
	}

	expiryHours := int(models.EmailChangeTTL.Hours())
	err = s.enqueuer.Enqueue(ctx, SendEmailChangeArgs{
		Target:      EmailChangeTargetOld,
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
	return s.enqueuer.Enqueue(ctx, SendEmailChangeArgs{
		Target:      EmailChangeTargetNew,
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

	baseDomain, projectName, err := s.resolveBase(ctx, string(kind), project)
	if err != nil {
		return err
	}

	projectID := s.jobProjectID(actor, project)
	token, ttl, err := s.actionTokens.Mint(ctx, purpose, actor.ID, projectID)
	if err != nil {
		return err
	}

	return s.enqueuer.Enqueue(ctx, SendAuthEmailArgs{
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
func (s *Sender) resolveBase(_ context.Context, kind string, project *models.Project) (baseDomain, projectName string, err error) {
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
