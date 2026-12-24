// Package jobs holds the one declaration of Payssage's background work:
// which job kinds exist and how often the periodic ones run. The handlers
// live with their feature (features/webhooks/jobs); the carrier is chosen
// by the app wiring, and nothing here knows it.
package jobs

import (
	"time"

	"payssage/internal/audit"
	"payssage/internal/features/accounts"
	"payssage/internal/features/deletion"
	"payssage/internal/features/intents"
	"payssage/internal/features/sandbox"
	"payssage/internal/features/sellers"
	webhooks "payssage/internal/features/webhooks/jobs"
	"payssage/internal/notify"
	"payssage/internal/seal"
	"payssage/ports"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	"resty.dev/v3"
)

type Deps struct {
	Deliveries ports.WebhookDeliveryRepo
	Events     ports.WebhookEventRepo
	Endpoints  ports.WebhookEndpointRepo
	Intents    ports.IntentRepo
	Payments   *intents.Operations
	Sandbox    *sandbox.Store
	Notifier   *notify.Notifier
	Audit      *audit.Log
	Deletion   *deletion.Operations
	Accounts   *accounts.Operations
	Sellers    ports.SellerRepo
	OAuth      ports.OAuthStateRepo
	Vault      *seal.Vault
	HTTPClient *resty.Client
	Enqueuer   libjobs.Enqueuer
}

func Registry(d Deps) *libjobs.Registry {
	reg := libjobs.NewRegistry()
	libjobs.Register(reg, webhooks.NewDeliverWebhookWorker(d.Deliveries, d.Events, d.Intents, d.Endpoints, d.HTTPClient).Work,
		libjobs.GiveUpWith(webhooks.FailDelivery))
	libjobs.Register(reg, webhooks.NewFailWebhookDeliveryWorker(d.Deliveries, d.Endpoints, d.Enqueuer).Work)
	libjobs.Register(reg, webhooks.NewRedriveWebhookDeliveriesWorker(d.Deliveries, d.Enqueuer).Work)
	libjobs.Register(reg, webhooks.NewForgetMessagesWorker(d.Events).Work)
	libjobs.Register(reg, sellers.NewSealWorker(d.Sellers, d.OAuth, d.Vault).Work)
	libjobs.Register(reg, d.Payments.Check)
	libjobs.Register(reg, d.Payments.CheckRefund)
	libjobs.Register(reg, d.Payments.Sweep)
	libjobs.Register(reg, d.Sandbox.Cleanup)
	libjobs.Register(reg, d.Audit.Append)
	libjobs.Register(reg, d.Audit.Cleanup)
	libjobs.Register(reg, d.Deletion.Erase)
	libjobs.Register(reg, d.Accounts.Check)
	libjobs.Register(reg, d.Notifier.Wallet)
	libjobs.Register(reg, d.Notifier.TellPerson)
	libjobs.Register(reg, d.Notifier.Invite)
	libjobs.Register(reg, d.Notifier.SendEmail)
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
	return []libjobs.Periodic{
		{Job: webhooks.RedriveWebhookDeliveriesArgs{}, Every: RedriveInterval, RunOnStart: true},
		{Job: webhooks.ForgetMessagesArgs{}, Every: RedriveInterval, RunOnStart: true},
		{Job: intents.SweepArgs{}, Every: RedriveInterval, RunOnStart: true},
		{Job: sandbox.CleanupArgs{}, Every: RedriveInterval, RunOnStart: true},
		{Job: deletion.EraseArgs{}, Every: RedriveInterval, RunOnStart: true},
		{Job: accounts.CheckArgs{}, Every: RedriveInterval, RunOnStart: true},
		{Job: audit.CleanupArgs{}, Every: RedriveInterval, RunOnStart: true},
		{Job: sellers.SealArgs{}, Every: RedriveInterval, RunOnStart: true},
	}
}
