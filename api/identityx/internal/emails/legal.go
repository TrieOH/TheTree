package emails

import (
	"context"
	"time"
	"uuid"

	"IdentityX/models"
	"IdentityX/ports"
)

// LegalNotifier queues the notice of a new major: one job per version, which
// the worker sends to each of the project's users.
type LegalNotifier struct{ enqueuer Enqueuer }

var _ ports.LegalNotifier = (*LegalNotifier)(nil)

func NewLegalNotifier(enqueuer Enqueuer) *LegalNotifier { return &LegalNotifier{enqueuer: enqueuer} }

// NotifyPublished queues the notice. The job reads the text by the version's
// id: a queue message is too small to carry a long document.
func (n *LegalNotifier) NotifyPublished(ctx context.Context, project *models.Project, doc *models.LegalDocument) error {
	args := SendLegalUpdateArgs{DocumentID: doc.ID, ProjectID: project.ID, ProjectName: project.Name}
	if project.Domain != nil {
		args.ProjectDomain = DomainHost(*project.Domain)
	}
	return n.enqueuer.Enqueue(ctx, args)
}

// SendLegalUpdateArgs is the job that emails a new major to every human of
// the project. It carries no action token: the email only informs.
type SendLegalUpdateArgs struct {
	DocumentID    uuid.UUID `json:"document_id"`
	ProjectID     uuid.UUID `json:"project_id"`
	ProjectName   string    `json:"project_name"`
	ProjectDomain string    `json:"project_domain,omitempty"`
}

func (SendLegalUpdateArgs) Kind() string { return "legal_update_email.send" }

// LegalData are the variables of a legal document's notice. The recipient's
// Email is left to the caller.
func LegalData(args SendLegalUpdateArgs, doc *models.LegalDocument) (Data, error) {
	content, err := RenderMarkdown(doc.Content)
	if err != nil {
		return Data{}, err
	}
	return Data{
		ProjectName:   args.ProjectName,
		ProjectDomain: args.ProjectDomain,
		DocumentName:  doc.Kind.Name(),
		TosVersion:    doc.Version.String(),
		ChangeSummary: doc.Summary,
		EffectiveDate: doc.EffectiveAt.Format(time.DateOnly),
		TosContent:    content,
	}, nil
}
