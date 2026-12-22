package legal_documents

import (
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5"
)

func (repo *Repo) NotifyScope(ctx context.Context, projectID *uuid.UUID, n models.Notification) (int, error) {
	rows, err := repo.db(ctx).NotifyActiveHumans(ctx, sqlc.NotifyActiveHumansParams{
		ProjectID: projectID, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return int(rows), repo.dbe(err)
}

func (repo *Repo) NotifyProjectOwners(ctx context.Context, belowMajor *int, n models.Notification) (int, error) {
	rows, err := repo.db(ctx).NotifyProjectOwners(ctx, sqlc.NotifyProjectOwnersParams{
		BelowMajor: belowMajor, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return int(rows), repo.dbe(err)
}

func (repo *Repo) NotifyActorOnce(ctx context.Context, n models.Notification) error {
	_, err := repo.db(ctx).NotifyActiveHumanOnce(ctx, sqlc.NotifyActiveHumanOnceParams{
		ActorID: n.ActorID, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return repo.dbe(err)
}

func (repo *Repo) NotifyActor(ctx context.Context, n models.Notification) error {
	_, err := repo.db(ctx).NotifyActiveHuman(ctx, sqlc.NotifyActiveHumanParams{
		ActorID: n.ActorID, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return repo.dbe(err)
}

func (repo *Repo) NotifySuperAdmins(ctx context.Context, n models.Notification) error {
	_, err := repo.db(ctx).NotifySuperAdmins(ctx, sqlc.NotifySuperAdminsParams{
		Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return repo.dbe(err)
}

func (repo *Repo) ResolveNotifications(ctx context.Context, kind string, documentID uuid.UUID, status string) error {
	return repo.dbe(repo.db(ctx).ResolveNotificationsByReference(ctx, sqlc.ResolveNotificationsByReferenceParams{
		Kind: kind, ReferenceID: &documentID, Status: status,
	}))
}

func (repo *Repo) CreateNotice(ctx context.Context, notice models.LegalNotice) (bool, error) {
	q := repo.db(ctx)
	created, err := q.InsertLegalNotice(ctx, sqlc.InsertLegalNoticeParams{
		DocumentID: notice.DocumentID, Purpose: string(notice.Purpose), PublisherID: notice.PublisherID,
	})
	if err != nil || created == 0 {
		return false, repo.dbe(err)
	}
	if notice.Purpose == models.LegalReminder {
		_, err = q.AddReminderRecipients(ctx, notice.DocumentID)
	} else {
		_, err = q.AddAnnouncementRecipients(ctx, notice.DocumentID)
	}
	return err == nil, repo.dbe(err)
}

func (repo *Repo) ListMajorsToRemind(ctx context.Context, before time.Time) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).ListLegalMajorsToRemind(ctx, before)
	return ids, repo.dbe(err)
}

func (repo *Repo) ListUnfinishedNotices(ctx context.Context) ([]models.LegalNotice, error) {
	rows, err := repo.db(ctx).ListUnfinishedLegalNotices(ctx)
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListUnfinishedLegalNoticesRow) models.LegalNotice {
		return models.LegalNotice{DocumentID: src.DocumentID, Purpose: models.LegalNoticePurpose(src.Purpose)}
	})
}

func (repo *Repo) GetNotice(ctx context.Context, documentID uuid.UUID, purpose models.LegalNoticePurpose) (*models.LegalNotice, error) {
	row, err := repo.db(ctx).GetLegalNotice(ctx, sqlc.GetLegalNoticeParams{DocumentID: documentID, Purpose: string(purpose)})
	return database.One(row, err, repo.dbe, func(src sqlc.LegalNotice) models.LegalNotice {
		return models.LegalNotice{
			DocumentID: src.DocumentID, Purpose: models.LegalNoticePurpose(src.Purpose),
			PublisherID: src.PublisherID, FinishedAt: src.FinishedAt,
		}
	})
}

func (repo *Repo) GetNoticeDocument(ctx context.Context, documentID uuid.UUID) (*models.LegalDocument, error) {
	intro, err := repo.GetByID(ctx, documentID)
	if err != nil {
		return nil, err
	}
	row, err := repo.db(ctx).GetLegalMajorText(ctx, documentID)
	if err != nil {
		return nil, repo.dbe(err)
	}
	doc := mapDocument(row)
	doc.Summary = intro.Summary
	doc.EffectiveAt = intro.EffectiveAt
	return &doc, nil
}

func (repo *Repo) Claim(ctx context.Context, notice *models.LegalNotice, lease time.Duration) (*models.LegalNoticeRecipient, error) {
	row, err := repo.db(ctx).ClaimLegalNoticeRecipient(ctx, sqlc.ClaimLegalNoticeRecipientParams{
		DocumentID: notice.DocumentID, Purpose: string(notice.Purpose), LeaseUntil: time.Now().Add(lease),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // nobody's turn is an answer here
	}
	return database.One(row, err, repo.dbe, func(src sqlc.ClaimLegalNoticeRecipientRow) models.LegalNoticeRecipient {
		return models.LegalNoticeRecipient{ActorID: src.ActorID, Email: src.Email, Attempts: src.Attempts}
	})
}

func (repo *Repo) MarkSent(ctx context.Context, notice *models.LegalNotice, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).MarkLegalNoticeSent(ctx, sqlc.MarkLegalNoticeSentParams{
		DocumentID: notice.DocumentID, Purpose: string(notice.Purpose), ActorID: actorID,
	}))
}

func (repo *Repo) MarkAttemptFailed(ctx context.Context, notice *models.LegalNotice, actorID uuid.UUID, next *time.Time) error {
	params := sqlc.MarkLegalNoticeAttemptFailedParams{
		DocumentID: notice.DocumentID, Purpose: string(notice.Purpose), ActorID: actorID,
		GiveUp: next == nil, NextAttemptAt: time.Now(),
	}
	if next != nil {
		params.NextAttemptAt = *next
	}
	return repo.dbe(repo.db(ctx).MarkLegalNoticeAttemptFailed(ctx, params))
}

func (repo *Repo) Skip(ctx context.Context, notice *models.LegalNotice, everyone bool) error {
	return repo.dbe(repo.db(ctx).SkipLegalNoticeRecipients(ctx, sqlc.SkipLegalNoticeRecipientsParams{
		DocumentID: notice.DocumentID, Purpose: string(notice.Purpose), Everyone: everyone,
	}))
}

func (repo *Repo) Progress(ctx context.Context, notice *models.LegalNotice) (*models.LegalNoticeProgress, error) {
	row, err := repo.db(ctx).GetLegalNoticeProgress(ctx, sqlc.GetLegalNoticeProgressParams{
		DocumentID: notice.DocumentID, Purpose: string(notice.Purpose),
	})
	return database.One(row, err, repo.dbe, func(src sqlc.GetLegalNoticeProgressRow) models.LegalNoticeProgress {
		return models.LegalNoticeProgress{Pending: src.Pending, Failed: src.Failed, NextAttemptAt: src.NextAttemptAt}
	})
}

func (repo *Repo) Finish(ctx context.Context, notice *models.LegalNotice) (bool, error) {
	n, err := repo.db(ctx).FinishLegalNotice(ctx, sqlc.FinishLegalNoticeParams{
		DocumentID: notice.DocumentID, Purpose: string(notice.Purpose),
	})
	return n > 0, repo.dbe(err)
}
