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
	GetCurrent(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error)
	GetVersion(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, version models.LegalVersion) (*models.LegalDocument, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.LegalDocument, error)
	// ListVersions lists every published version, newest first.
	ListVersions(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalDocumentVersion, error)
	Publish(ctx context.Context, doc models.LegalDocument) (*models.LegalDocument, error)

	// RecordAcceptance stores an acceptance, false when the actor had
	// already accepted that version: the first record stands.
	RecordAcceptance(ctx context.Context, acceptance models.NewLegalAcceptance) (bool, error)
	GetAcceptance(ctx context.Context, actorID, documentID uuid.UUID) (*models.LegalAcceptance, error)
	// HasAcceptedMajor reports whether the actor accepted any version of the
	// major, or of a later one.
	HasAcceptedMajor(ctx context.Context, actorID uuid.UUID, kind models.LegalDocumentKind, projectID *uuid.UUID, major int) (bool, error)
	ListAcceptances(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalAcceptance, error)
	// DisownAcceptances stops counting what was accepted on an account that
	// turned out to be somebody else's.
	DisownAcceptances(ctx context.Context, actorID uuid.UUID) error
}

// LegalDocumentReader reads one published version, for the notice job.
type LegalDocumentReader interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.LegalDocument, error)
}

// LegalRetention is what the cleanup job does to deleted accounts' records.
type LegalRetention interface {
	// ForgetClients clears the IP and user agent of the records of accounts
	// deleted before the time.
	ForgetClients(ctx context.Context, deletedBefore time.Time) (int64, error)
	// DeleteExpired deletes the records of accounts deleted before the time.
	DeleteExpired(ctx context.Context, deletedBefore time.Time) (int64, error)
}

// LegalNotifier tells a project's users about a new major. internal/emails
// implements it over the job queue.
type LegalNotifier interface {
	NotifyPublished(ctx context.Context, project *models.Project, doc *models.LegalDocument) error
}
