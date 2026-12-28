package app

import (
	"context"
	"net/http"

	"univents/gen/db"
	"univents/gen/errs"
	queued "univents/gen/jobs"
	"univents/gen/openapi"
	"univents/gen/server"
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
	"univents/internal/rules/authz"
	"univents/models"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/go-chi/chi/v5"
)

// Build wires Univents on the kit (ADR-0014). Univents-only infrastructure
// — the Payssage client and its wallet check, the store notifier — is opened
// here rather than as modules: no other Backend uses it.
func Build(cfg Config) backend.BuildFunc {
	return func(ctx context.Context, d *backend.Deps, r chi.Router) error {
		pay := SetupPayssage(cfg)
		if cfg.PayssageVerifyWalletOnBoot {
			err := VerifyPayssageWallet(ctx, pay, cfg.PayssageWalletID)
			if err != nil {
				return err
			}
		}
		notifier := database.NewNotifier(d.DB.Config().ConnString())

		changes := database.Publisher{Channel: models.ChangesChannel, To: notifier}

		queries := db.NewDB(d.DB)
		az := authz.New(queries)
		people := identityx.NewAccounts(d.IDX.Client.Actors)
		queue := queued.NewQueue(d.Jobs)

		badgesOps := badges.New(badges.Deps{DB: queries, Accounts: people, Queue: queue, Email: d.Email, Authz: az, AppURL: cfg.AppURL})
		wsOps := ws.New(ws.Deps{DB: queries, Intents: pay, Notifier: notifier})

		srv := server.New(
			badgesOps,
			certifications.New(certifications.Deps{
				DB: queries, Queue: queue, Authz: az, Email: d.Email, AppURL: cfg.AppURL, HmacSecret: cfg.HmacSecret,
			}),
			checkouts.New(checkouts.Deps{
				DB: queries, Authz: az, Badges: badgesOps, Sockets: wsOps, Accounts: people,
				Payssage: pay, WalletID: cfg.PayssageWalletID, Queue: queue, Changes: changes,
			}),
			editions.New(editions.Deps{DB: queries, Authz: az, Badges: badgesOps}),
			events.New(events.Deps{DB: queries, Accounts: people, Authz: az, Badges: badgesOps}),
			payments.New(payments.Deps{
				DB: queries, Payssage: pay, Authz: az, WalletID: cfg.PayssageWalletID, AppURL: cfg.AppURL,
			}),
			products.New(products.Deps{DB: queries, Authz: az}),
			programs.New(programs.Deps{DB: queries, Authz: az, Changes: changes}),
			purchases.New(purchases.Deps{DB: queries, Email: d.Email, Changes: changes, AppURL: cfg.AppURL}),
			signatures.New(signatures.Deps{
				DB: queries, Email: d.Email, HmacSecret: cfg.HmacSecret, Authz: az, AppURL: cfg.AppURL,
			}),
			store.New(store.Deps{DB: queries, Notifier: notifier}),
			ticket_types.New(ticket_types.Deps{DB: queries, Authz: az}),
			webhooks.New(webhooks.Deps{
				DB: queries, Badges: badgesOps, Changes: changes, Queue: queue, Secret: cfg.PayssageWebhookSecret,
			}),
			wsOps,
		)

		err := d.Jobs.Start(srv)
		if err != nil {
			return err
		}

		chains, err := d.Chains(d.IDX.Auth)
		if err != nil {
			return err
		}
		if cfg.LegalAcceptanceRequired {
			// No route stays open: people take their data and close their account in
			// IdentityX.
			err = httpserver.AddGuards(chains, identityx.LegalGuard(errs.ErrLegalAcceptanceOverdue))
			if err != nil {
				return err
			}
		}
		// Capture raw body before strict decoding so Payssage webhook signatures
		// verify against exact bytes.
		openapi.Mount(r, srv, chains, httpserver.CaptureRawBody("/webhooks/"))
		mountRaw(r, srv)
		return nil
	}
}

// mountRaw mounts the realtime routes outside the strict handler: the WS
// handshake cannot carry Authorization headers (uses a one-time query token),
// and SSE must stream without strict-server body buffering. Both are documented
// in the spec's description block, not as spec ops.
func mountRaw(r chi.Router, h *server.Server) {
	r.Get("/editions/{edition_id}/store/stream", h.ServeStoreStream)
	r.Handle("/ws", http.HandlerFunc(h.ServeWS))
}
