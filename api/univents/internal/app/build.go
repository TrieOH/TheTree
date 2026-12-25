package app

import (
	"context"

	"univents/internal/accounts"
	"univents/internal/authz"
	"univents/internal/config"
	"univents/internal/features/badges"
	"univents/internal/features/certifications"
	"univents/internal/features/checkouts"
	"univents/internal/features/editions"
	"univents/internal/features/events"
	"univents/internal/features/payments"
	"univents/internal/features/products"
	"univents/internal/features/programs"
	"univents/internal/features/purchases"
	"univents/internal/features/signatures"
	"univents/internal/features/store"
	"univents/internal/features/ticket_types"
	"univents/internal/features/webhooks"
	"univents/internal/features/ws"
	"univents/internal/jobs"
	"univents/internal/notify"
	"univents/internal/openapi"
	"univents/internal/sqlc"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"

	"github.com/go-chi/chi/v5"
)

// Build wires Univents on the kit (ADR-0014). Univents-only infrastructure
// — the Payssage client and its wallet check, the store notifier — is opened
// here rather than as modules: no other Backend uses it.
func Build(cfg config.Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		pay := SetupPayssage(cfg)
		if cfg.PayssageVerifyWalletOnBoot {
			err := VerifyPayssageWallet(ctx, pay, cfg.PayssageWalletID)
			if err != nil {
				return err
			}
		}
		notifier := database.NewNotifier(d.DB.Config().ConnString())

		changes := notify.Publisher{Notifier: notifier}

		db := sqlc.NewDB(d.DB)
		az := authz.New(db)
		people := accounts.New(d.IDX.Client.Actors)

		d.Jobs.Serve(jobs.Registry(jobs.Deps{
			DB: db, Email: d.Email, Changes: changes, AppURL: cfg.AppURL, HmacSecret: cfg.HmacSecret,
		}))

		badgesOps := badges.New(badges.Deps{DB: db, Accounts: people, Jobs: d.Jobs, Authz: az, AppURL: cfg.AppURL})
		wsOps := ws.New(ws.Deps{DB: db, Intents: pay, Notifier: notifier})

		srv := newServer(
			badges.NewHandlers(badgesOps),
			certifications.NewHandlers(certifications.New(certifications.Deps{DB: db, Jobs: d.Jobs, Authz: az})),
			checkouts.NewHandlers(checkouts.New(checkouts.Deps{
				DB: db, Authz: az, Badges: badgesOps, Sockets: wsOps, Accounts: people,
				Payssage: pay, WalletID: cfg.PayssageWalletID, Jobs: d.Jobs, Changes: changes,
			})),
			editions.NewHandlers(editions.New(editions.Deps{DB: db, Authz: az, Badges: badgesOps})),
			events.NewHandlers(events.New(events.Deps{DB: db, Accounts: people, Authz: az, Badges: badgesOps})),
			payments.NewHandlers(payments.New(payments.Deps{
				DB: db, Payssage: pay, Authz: az, WalletID: cfg.PayssageWalletID, AppURL: cfg.AppURL,
			})),
			products.NewHandlers(products.New(products.Deps{DB: db, Authz: az})),
			programs.NewHandlers(programs.New(programs.Deps{DB: db, Authz: az, Changes: changes})),
			purchases.NewHandlers(purchases.New(purchases.Deps{DB: db})),
			signatures.NewHandlers(signatures.New(signatures.Deps{
				DB: db, Email: d.Email, HmacSecret: cfg.HmacSecret, Authz: az, AppURL: cfg.AppURL,
			})),
			store.NewHandlers(store.New(store.Deps{DB: db, Notifier: notifier})),
			ticket_types.NewHandlers(ticket_types.New(ticket_types.Deps{DB: db, Authz: az})),
			webhooks.NewHandlers(webhooks.New(webhooks.Deps{
				DB: db, Badges: badgesOps, Changes: changes, Jobs: d.Jobs, Secret: cfg.PayssageWebhookSecret,
			})),
			ws.NewHandlers(wsOps),
		)

		chains, err := d.Chains(d.IDX.Auth)
		if err != nil {
			return err
		}
		err = guardLegal(chains, cfg.LegalAcceptanceRequired)
		if err != nil {
			return err
		}
		// Capture raw body before strict decoding so Payssage webhook signatures
		// verify against exact bytes.
		openapi.Mount(r, srv, chains, httpserver.CaptureRawBody("/webhooks/"))
		mountRaw(r, srv)
		return nil
	}
}
