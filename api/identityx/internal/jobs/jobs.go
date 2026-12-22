// Package jobs holds IdentityX's background work: the handlers, and the one
// declaration of which jobs exist and how often the periodic ones run. The
// carrier is chosen by the app wiring; nothing here knows it.
package jobs

import (
	"time"

	"IdentityX/internal/audit"
	"IdentityX/internal/domains"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/email_templates"
	"IdentityX/internal/features/invitations"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/features/notifications"
	"IdentityX/internal/features/reports"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

// Deps are what the handlers need.
type Deps struct {
	Queries      *sqlc.Queries
	Tx           database.TxRunner
	ActionTokens *tokens.ActionTokenManager
	Keys         *keys.Manager
	Email        email.Sender
	Projects     ports.ProjectDomainRepo
	DNS          domains.Resolver
	Audit        *audit.Log
	Hasher       *keyedhash.Hasher
	LegalMailer  *LegalMailer
	Verification *verification.Operations
	// Jobs purges the edge cache after a job changed something public.
	Jobs libjobs.Enqueuer
}

// Registry registers every IdentityX job kind.
func Registry(d Deps) *libjobs.Registry {
	reg := libjobs.NewRegistry()
	libjobs.Register(reg, NewCleanupBlacklistWorker(d.Queries).Work)
	libjobs.Register(reg, NewCleanupActionTokensWorker(d.ActionTokens, authn.NewEmailChangeRepo(d.Queries)).Work)
	libjobs.Register(reg, NewRotateKeysWorker(d.Keys).Work)
	libjobs.Register(reg, workJWKSChanged)
	libjobs.Register(reg, NewSendAuthEmailWorker(d.Email, email_templates.NewRepo(d.Queries)).Work)
	libjobs.Register(reg, NewSendEmailChangeWorker(d.Email).Work)
	libjobs.Register(reg, NewSendInvitationEmailWorker(d.Email).Work)
	libjobs.Register(reg, NewCleanupInvitationsWorker(invitations.NewRepo(d.Queries), notifications.NewRepo(d.Queries), transfers.NewRepo(d.Queries)).Work)
	eraser := NewEraser(d.Queries, d.Tx, d.Audit, d.Hasher, d.Jobs)
	libjobs.Register(reg, eraser.PurgeAccounts)
	libjobs.Register(reg, eraser.EraseDeleted)
	libjobs.Register(reg, NewRecheckDomainsWorker(d.Projects, d.DNS, d.Tx, d.Audit, d.Jobs, d.Verification).Work)
	libjobs.Register(reg, d.LegalMailer.SendNotice)
	libjobs.Register(reg, d.LegalMailer.SendTest)
	libjobs.Register(reg, d.LegalMailer.RunDaily)
	libjobs.Register(reg, NewAppendAuditEntryWorker(audit_log.NewRepo(d.Queries)).Work)
	libjobs.Register(reg, NewCleanupAuditLogWorker(audit_log.NewRepo(d.Queries)).Work)
	libjobs.Register(reg, NewCleanupLegalAcceptancesWorker(legal_documents.NewRepo(d.Queries)).Work)
	libjobs.Register(reg, NewSendModerationEmailWorker(d.Email).Work)
	libjobs.Register(reg, NewCleanupModerationWorker(moderation.NewRepo(d.Queries), reports.NewRepo(d.Queries)).Work)
	mailer := NewVerificationMailer(d.Email)
	libjobs.Register(reg, mailer.SendNotice)
	libjobs.Register(reg, mailer.SendConfirmation)
	libjobs.Register(reg, NewCheckVerificationsWorker(d.Verification).Work)
	libjobs.Register(reg, workPurgeCache)
	return reg
}

// DomainRecheckInterval is how often verified domains are re-checked:
// daily, on the same wake-up as the cleanups.
const DomainRecheckInterval = 24 * time.Hour

// LegalDailyInterval is how often scheduled legal documents are published
// and reminders written. Both are counted in days, and the Worker's cron
// fires as a day starts in Brasilia.
const LegalDailyInterval = 24 * time.Hour

// VerificationInterval is how often every project's verification is looked at
// again. Graces are counted in days.
const VerificationInterval = 24 * time.Hour

// CleanupInterval is the blacklist and action-token sweep cadence. Lookups
// already ignore expired rows, so the sweep only bounds table growth; daily
// keeps the Cloudflare container asleep the rest of the day.
const CleanupInterval = 24 * time.Hour

// Periodic declares the recurring jobs. The in-process runner runs them on
// tickers; on Cloudflare the Worker's cron triggers fire the same kinds, so
// keep its crons in step with these cadences.
//
// Boot provisions every scope's keys inline, so the rotation job does not
// run on start: it is the ongoing heartbeat that rotates and sweeps keys
// while the service stays up.
func Periodic(rotateKeysEvery time.Duration) []libjobs.Periodic {
	return []libjobs.Periodic{
		{Job: CleanupBlacklistArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: CleanupActionTokensArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: CleanupInvitationsArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: PurgeDeactivatedActorsArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: EraseDeletedArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: CleanupAuditLogArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: CleanupLegalAcceptancesArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: CleanupModerationArgs{}, Every: CleanupInterval, RunOnStart: true},
		{Job: LegalDailyArgs{}, Every: LegalDailyInterval, RunOnStart: true},
		{Job: CheckVerificationsArgs{}, Every: VerificationInterval, RunOnStart: true},
		{Job: RotateKeysArgs{}, Every: rotateKeysEvery, RunOnStart: false},
		{Job: RecheckDomainsArgs{}, Every: DomainRecheckInterval, RunOnStart: false},
	}
}
