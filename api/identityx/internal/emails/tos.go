package emails

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"IdentityX/models"
)

// TosNotifier enqueues the ToS-change notification job: one job per
// update, fanned out to the project's users by the worker. It is the ToS
// module's only contact with the queue; the token-minting Sender stays
// untouched because ToS notifications carry no action token.
type TosNotifier struct {
	enqueuer Enqueuer
	appURL   string
	appName  string
}

func NewTosNotifier(enqueuer Enqueuer, platform ...string) *TosNotifier {
	n := &TosNotifier{enqueuer: enqueuer}
	if len(platform) > 0 {
		n.appURL = platform[0]
	}
	if len(platform) > 1 {
		n.appName = platform[1]
	}
	return n
}

// NotifyUpdate enqueues the notification for a created or updated ToS.
// For a project ToS, project must carry a domain; for the platform ToS
// (project == nil), appURL must be configured.
func (n *TosNotifier) NotifyUpdate(ctx context.Context, project *models.Project, tos *models.TermsOfService) error {
	if project == nil {
		if n.appURL == "" {
			return errors.New("cannot enqueue platform ToS notification: no app URL configured")
		}
		domain := n.appURL
		if !strings.Contains(domain, "://") {
			domain = "https://" + domain
		}
		name := n.appName
		if name == "" {
			name = "IdentityX"
		}
		return n.enqueuer.Enqueue(ctx, SendTosUpdateArgs{
			ProjectID:     nil,
			ProjectName:   name,
			BaseDomain:    domain,
			TosVersion:    tos.Version,
			TosContent:    tos.Content,
			EffectiveDate: tos.EffectiveAt.Format(time.DateOnly),
		})
	}

	if project.Domain == nil {
		return fmt.Errorf(
			"cannot enqueue ToS notification for project %s: no domain configured",
			project.ID,
		)
	}
	domain := *project.Domain
	if !strings.Contains(domain, "://") {
		domain = "https://" + domain
	}

	projectID := project.ID
	return n.enqueuer.Enqueue(ctx, SendTosUpdateArgs{
		ProjectID:     &projectID,
		ProjectName:   project.Name,
		BaseDomain:    domain,
		TosVersion:    tos.Version,
		TosContent:    tos.Content,
		EffectiveDate: tos.EffectiveAt.Format(time.DateOnly),
	})
}
