package ports

import (
	"context"
	"uuid"

	"IdentityX/models"
)

// BanChecker answers whether a ban stands in the way.
type BanChecker interface {
	// SessionBlock is what keeps the account from starting a session.
	SessionBlock(ctx context.Context, actorID uuid.UUID) (models.SessionBlock, error)
	// ProjectBlocked reports whether the project, or the owner of a personal
	// one, is banned.
	ProjectBlocked(ctx context.Context, projectID uuid.UUID) (bool, error)
	ActorBanned(ctx context.Context, actorID uuid.UUID) (bool, error)
	// FindIdentityBan is the ban that keeps any of the hashes out of the
	// scope, nil when there is none.
	FindIdentityBan(ctx context.Context, projectID *uuid.UUID, hashes []string) (*models.PersonBan, error)
}

type ModerationRepo interface {
	CreateBan(ctx context.Context, ban models.NewBan) (uuid.UUID, error)
	// ListBans lists the bans in effect of a project's users, or of the
	// platform's projects and accounts. hash limits it to who it keeps out.
	ListBans(ctx context.Context, projectID *uuid.UUID, hash *string) ([]models.Ban, error)
	GetProjectBan(ctx context.Context, projectID uuid.UUID) (*models.Ban, error)
	GetUserBan(ctx context.Context, projectID *uuid.UUID, actorID uuid.UUID) (*models.Ban, error)
	// LiftBan ends a ban and forgets its hashes, false when it had ended.
	LiftBan(ctx context.Context, id, by uuid.UUID) (bool, error)

	CreateWarning(ctx context.Context, warning models.ProjectWarning) (*models.ProjectWarning, error)
	ListWarnings(ctx context.Context, projectID uuid.UUID) ([]models.ProjectWarning, error)
	// Notify puts n in front of n.ActorID, if that account is active.
	Notify(ctx context.Context, n models.Notification) error
}

// BanIdentityStore is what keeps the traces of a banned person.
type BanIdentityStore interface {
	// KnownEmails are the account's email, the ones it had lately, and those
	// of its linked sign-ins.
	KnownEmails(ctx context.Context, actorID uuid.UUID) ([]string, error)
	LinkedIdentities(ctx context.Context, actorID uuid.UUID) ([]models.ActorExternalIdentities, error)
	AddHashes(ctx context.Context, banID, actorID uuid.UUID, hashes []string) error
	// ActiveUserBans maps the banned accounts among actorIDs to their ban.
	ActiveUserBans(ctx context.Context, actorIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
}

type ReportRepo interface {
	// FindProject is the project that has one of the domains verified, the
	// longest first, nil when none has.
	FindProject(ctx context.Context, domains []string) (*uuid.UUID, error)
	Create(ctx context.Context, report models.Report) (uuid.UUID, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Report, error)
	List(ctx context.Context, in models.ListReportsInput, limit int) ([]models.Report, error)
	// Handle sets the status, and the note unless it's nil.
	Handle(ctx context.Context, id uuid.UUID, status models.ReportStatus, note *string, by uuid.UUID) error
	// NotifyPlatformAdmins puts n in front of every one. n.ActorID is ignored.
	NotifyPlatformAdmins(ctx context.Context, n models.Notification) error
}
