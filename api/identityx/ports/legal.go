package ports

import (
	"IdentityX/models"
	"context"
	"time"
	"uuid"
)

// LegalRepo stores the published legal documents and who accepted them. A
// nil projectID is the platform's own documents.
type LegalRepo interface {
	// LockPublishing holds the document's publishing lock until the
	// transaction ends; call it inside one, then GetCurrent.
	LockPublishing(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) error
	// GetCurrent returns the newest published version, in effect yet or not.
	// A withdrawn one doesn't count.
	GetCurrent(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error)
	// GetLatest is GetCurrent with the withdrawn versions, which keep their
	// numbers.
	GetLatest(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error)
	GetVersion(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, version models.LegalVersion) (*models.LegalDocument, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.LegalDocument, error)
	// AddTranslations puts the version's other languages in a document that
	// was just read: reads only have the Portuguese text.
	AddTranslations(ctx context.Context, doc *models.LegalDocument) error
	// ListVersions lists every published version, newest first.
	ListVersions(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalDocumentVersion, error)
	// Publish stores the version with all of its languages, in the caller's
	// transaction when it has more than one.
	Publish(ctx context.Context, doc models.LegalDocument) (*models.LegalDocument, error)

	// WithdrawMajor takes back every version of a major that isn't in effect
	// yet, and returns their ids.
	WithdrawMajor(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, major int) ([]uuid.UUID, error)

	// RecordAcceptance stores an acceptance, false when the actor had
	// already accepted that version: the first record stands.
	RecordAcceptance(ctx context.Context, acceptance models.NewLegalAcceptance) (bool, error)
	GetAcceptance(ctx context.Context, actorID, documentID uuid.UUID) (*models.LegalAcceptance, error)
	// HasAcceptedMajor reports whether the actor accepted any version of the
	// major, or of a later one.
	HasAcceptedMajor(ctx context.Context, actorID uuid.UUID, kind models.LegalDocumentKind, projectID *uuid.UUID, major int) (bool, error)
	// Standing is where an actor stands with the published documents of the
	// scope, among kinds.
	Standing(ctx context.Context, actorID uuid.UUID, projectID *uuid.UUID, kinds []models.LegalDocumentKind) ([]models.LegalStanding, error)
	// CountActiveUsers is how many people a major of the scope reaches.
	CountActiveUsers(ctx context.Context, projectID *uuid.UUID) (int, error)
	ListVersionStats(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalVersionStats, error)
	// ProjectAgreement is where an active project stands with the project
	// agreement, and OwnerAgreements the same for every one a person owns.
	ProjectAgreement(ctx context.Context, projectID uuid.UUID) (*models.AgreementStanding, error)
	OwnerAgreements(ctx context.Context, ownerID uuid.UUID) ([]models.AgreementStanding, error)
	// CountProjectOwners and ListAgreementVersionStats are the counts of the
	// project agreement, among the owners of projects.
	CountProjectOwners(ctx context.Context) (int, error)
	ListAgreementVersionStats(ctx context.Context) ([]models.LegalVersionStats, error)
	ListAcceptances(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalAcceptance, error)
	// DisownAcceptances stops counting what was accepted on an account that
	// turned out to be somebody else's.
	DisownAcceptances(ctx context.Context, actorID uuid.UUID) error
}

// LegalRetention is what the cleanup job does to deleted accounts' records.
type LegalRetention interface {
	// ForgetClients clears the IP and user agent of the records of accounts
	// deleted before the time.
	ForgetClients(ctx context.Context, deletedBefore time.Time) (int64, error)
	// DeleteExpired deletes the records of accounts deleted before the time.
	DeleteExpired(ctx context.Context, deletedBefore time.Time) (int64, error)
}

// LegalDraftRepo stores what projects are still writing.
type LegalDraftRepo interface {
	GetDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDraft, error)
	// GetDraftForUpdate locks the draft until the transaction ends.
	GetDraftForUpdate(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDraft, error)
	// SaveDraft replaces the draft and takes it off its schedule.
	SaveDraft(ctx context.Context, in models.SaveLegalDraftInput) (*models.LegalDraft, error)
	// ScheduleDraft sets the draft's day and who chose it; both nil clears it.
	ScheduleDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind, publishAt *time.Time, by *uuid.UUID) (*models.LegalDraft, error)
	// DeleteDraft reports whether there was one.
	DeleteDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (bool, error)
	// ListDueDrafts lists the drafts of active projects scheduled until then.
	ListDueDrafts(ctx context.Context, until time.Time) ([]models.LegalDraft, error)
}

// LegalNoticeRepo writes the notices about majors: the in-app ones at once,
// and the emails as rows a job works through.
type LegalNoticeRepo interface {
	// NotifyScope puts n in front of every active person of the scope, and
	// returns how many. n.ActorID is ignored.
	NotifyScope(ctx context.Context, projectID *uuid.UUID, n models.Notification) (int, error)
	// NotifyActor is NotifyScope for n.ActorID, if that account is active.
	NotifyActor(ctx context.Context, n models.Notification) error
	// NotifyActorOnce is NotifyActor, unless they already have it.
	NotifyActorOnce(ctx context.Context, n models.Notification) error
	// NotifyProjectOwners is NotifyScope for the owners of projects: those
	// with one that belowMajor of the agreement isn't accepted for, or all.
	NotifyProjectOwners(ctx context.Context, belowMajor *int, n models.Notification) (int, error)
	NotifySuperAdmins(ctx context.Context, n models.Notification) error
	// ResolveNotifications marks the notifications about a version as read,
	// with the status they ended in.
	ResolveNotifications(ctx context.Context, kind string, documentID uuid.UUID, status string) error

	// CreateNotice stores an email and its recipients, in the caller's
	// transaction. It's false when the major already had that notice.
	CreateNotice(ctx context.Context, notice models.LegalNotice) (bool, error)
	// ListMajorsToRemind lists the majors without a reminder that take effect
	// between now and before.
	ListMajorsToRemind(ctx context.Context, before time.Time) ([]uuid.UUID, error)
	ListUnfinishedNotices(ctx context.Context) ([]models.LegalNotice, error)

	LegalNoticeQueue
}

// LegalNoticeQueue is what the sending job works through.
type LegalNoticeQueue interface {
	GetNotice(ctx context.Context, documentID uuid.UUID, purpose models.LegalNoticePurpose) (*models.LegalNotice, error)
	// GetNoticeDocument is what the notice is about: the major's summary and
	// effective date, with its newest text.
	GetNoticeDocument(ctx context.Context, documentID uuid.UUID) (*models.LegalDocument, error)
	// Claim takes the next recipient whose turn it is, for as long as lease,
	// and nil when there is none.
	Claim(ctx context.Context, notice *models.LegalNotice, lease time.Duration) (*models.LegalNoticeRecipient, error)
	MarkSent(ctx context.Context, notice *models.LegalNotice, actorID uuid.UUID) error
	// MarkAttemptFailed schedules the next attempt, or gives the recipient up
	// when next is nil.
	MarkAttemptFailed(ctx context.Context, notice *models.LegalNotice, actorID uuid.UUID, next *time.Time) error
	// Skip drops the recipients there is nothing to send to any more, or
	// everyone who is left.
	Skip(ctx context.Context, notice *models.LegalNotice, everyone bool) error
	Progress(ctx context.Context, notice *models.LegalNotice) (*models.LegalNoticeProgress, error)
	// Finish closes the notice. Only the first call returns true.
	Finish(ctx context.Context, notice *models.LegalNotice) (bool, error)
}
