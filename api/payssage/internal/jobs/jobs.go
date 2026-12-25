// Package jobs holds the one declaration of Payssage's background work:
// which job kinds exist and how often the periodic ones run. The handlers
// live with their feature (features/webhooks/jobs); the carrier is chosen
// by the app wiring, and nothing here knows it.
package jobs

import (
	"context"
	"time"

	"payssage/internal/audit"
	"payssage/internal/features/accounts"
	"payssage/internal/features/deletion"
	"payssage/internal/features/intents"
	"payssage/internal/features/sandbox"
	"payssage/internal/features/sellers"
	webhooks "payssage/internal/features/webhooks/jobs"
	"payssage/internal/notify"
	"payssage/internal/sqlc"

	libjobs "github.com/TrieOH/ts/kit/jobs"
)

type Deps struct {
	DB       *sqlc.DB
	Webhooks webhooks.Deps
	Payments *intents.Operations
	Sandbox  *sandbox.Store
	Notifier *notify.Notifier
	Audit    *audit.Log
	Deletion *deletion.Operations
	Accounts *accounts.Operations
	Sellers  *sellers.Operations
}

func Registry(d Deps) *libjobs.Registry {
	reg := libjobs.NewRegistry()
	libjobs.Register(reg, d.Webhooks.Deliver, libjobs.GiveUpWith(webhooks.FailDelivery))
	libjobs.Register(reg, d.Webhooks.Fail)
	libjobs.Register(reg, d.Payments.Check)
	libjobs.Register(reg, d.Payments.CheckRefund)
	d.Audit.Register(reg)
	libjobs.Register(reg, d.Notifier.Wallet)
	libjobs.Register(reg, d.Notifier.TellPerson)
	libjobs.Register(reg, d.Notifier.Invite)
	libjobs.Register(reg, d.Notifier.SendEmail)
	for name, work := range map[string]func(context.Context) error{
		webhooks.RedriveJob: d.Webhooks.Redrive,
		webhooks.ForgetJob:  d.Webhooks.Forget,
		intents.SweepJob:    d.Payments.Sweep,
		sandbox.CleanupJob:  d.Sandbox.Cleanup,
		deletion.EraseJob:   d.Deletion.Erase,
		accounts.CheckJob:   d.Accounts.Check,
		audit.CleanupJob:    d.DB.DeleteExpiredAuditEntries,
		sellers.SealJob:     d.Sellers.Seal,
	} {
		libjobs.RegisterFunc(reg, name, func(ctx context.Context, _ struct{}) error { return work(ctx) })
	}
	return reg
}

// RedriveInterval is how often unsent deliveries and overdue payment checks
// are re-enqueued. The sweeps only catch lost enqueues, a rare failure, so
// they run often enough to bound that delay without keeping the Cloudflare
// container awake.
const RedriveInterval = 6 * time.Hour

// Periodic declares the recurring jobs. The in-process runner runs them on
// tickers; on Cloudflare the Worker's cron triggers fire the same kinds, so
// keep its crons in step with these cadences.
func Periodic() []libjobs.Periodic {
	names := []string{
		webhooks.RedriveJob, webhooks.ForgetJob, intents.SweepJob, sandbox.CleanupJob, deletion.EraseJob, accounts.CheckJob, audit.CleanupJob, sellers.SealJob,
	}
	periodic := make([]libjobs.Periodic, 0, len(names))
	for _, name := range names {
		periodic = append(periodic, libjobs.Periodic{Job: libjobs.New(name, nil), Every: RedriveInterval, RunOnStart: true})
	}
	return periodic
}
