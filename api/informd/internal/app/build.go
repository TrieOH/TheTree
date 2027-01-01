package app

import (
	"context"
	"fmt"
	"time"

	"Informd/gen/db"
	"Informd/gen/errs"
	queued "Informd/gen/jobs"
	"Informd/gen/openapi"
	"Informd/gen/server"
	"Informd/internal/features/accounts"
	"Informd/internal/features/app_keys"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/deletion"
	"Informd/internal/features/erasure"
	"Informd/internal/features/files"
	"Informd/internal/features/form_links"
	"Informd/internal/features/form_sessions"
	"Informd/internal/features/forms"
	"Informd/internal/features/groups"
	"Informd/internal/features/invitations"
	"Informd/internal/features/members"
	"Informd/internal/features/namespaces"
	"Informd/internal/features/notifications"
	"Informd/internal/features/organizations"
	"Informd/internal/features/reports"
	"Informd/internal/features/responses"
	"Informd/internal/features/results"
	"Informd/internal/features/tags"
	"Informd/internal/features/transfers"
	"Informd/internal/features/unfinished"
	"Informd/internal/features/webhooks"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"lib/storage"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/netguard"
	"github.com/go-chi/chi/v5"
)

// webhookTimeout is how long an app has to answer a webhook.
const webhookTimeout = 10 * time.Second

func Build(cfg Config) backend.BuildFunc {
	return func(_ context.Context, d *backend.Deps, r chi.Router) error {
		queries := db.NewDB(d.DB)
		people := &respondents.Service{DB: queries, Secret: []byte(cfg.EncryptionKey), AppURL: cfg.AppURL}
		az, audit := authz.New(queries), audit_log.NewLog(queries, d.Jobs)

		events := &webhooks.Emitter{DB: queries, Queue: queued.NewQueue(d.Jobs)}
		keys := app_keys.New(app_keys.Deps{DB: queries, Authz: az, Audit: audit, Secret: []byte(cfg.EncryptionKey)})
		bucket, err := storage.New(cfg.Storage)
		if err != nil {
			return err
		}
		fileOps := files.New(files.Deps{
			DB: queries, Authz: az, People: people, Bucket: bucket, Limit: respondents.NewLimit(),
		})

		responseOps := responses.New(responses.Deps{
			DB: queries, Authz: az, Audit: audit, People: people, Limit: respondents.NewLimit(), Files: fileOps,
			Queue: queued.NewQueue(d.Jobs), Events: events, Email: d.Email, Copies: respondents.NewCopyLimit(),
		})

		trusted, err := netguard.ParseTrusted(cfg.WebhookTrustedHosts)
		if err != nil {
			return fmt.Errorf("WEBHOOK_TRUSTED_HOSTS: %w", err)
		}

		accountOps := accounts.New(accounts.Deps{DB: queries, IDX: d.IDX.Client, Audit: audit})
		srv := server.New(
			accountOps,
			keys,
			audit_log.New(audit_log.Deps{DB: queries, Authz: az}),
			deletion.New(deletion.Deps{DB: queries, Authz: az, Audit: audit, Queue: queued.NewQueue(d.Jobs), Events: events}),
			erasure.New(erasure.Deps{DB: queries, Authz: az, Audit: audit, Accounts: identityx.NewAccounts(d.IDX.Client.Actors), People: people}),
			fileOps,
			form_links.New(form_links.Deps{
				DB: queries, Authz: az, Audit: audit, People: people, Queue: queued.NewQueue(d.Jobs), Email: d.Email, AppURL: cfg.AppURL,
			}),
			form_sessions.New(form_sessions.Deps{DB: queries, Authz: az, People: people}),
			forms.New(forms.Deps{DB: queries, Authz: az, Audit: audit, People: people, Files: fileOps, Events: events, AppURL: cfg.AppURL, Accounts: accountOps}),
			groups.New(groups.Deps{DB: queries, Authz: az, Audit: audit}),
			invitations.New(invitations.Deps{
				DB: queries, Authz: az, Audit: audit, Accounts: identityx.NewAccounts(d.IDX.Client.Actors),
				Queue: queued.NewQueue(d.Jobs), Email: d.Email, AppURL: cfg.AppURL,
			}),
			members.New(members.Deps{DB: queries, Authz: az, Audit: audit}),
			namespaces.New(namespaces.Deps{DB: queries, Authz: az, Audit: audit, Accounts: accountOps}),
			notifications.New(notifications.Deps{
				DB: queries, Authz: az, Accounts: identityx.NewAccounts(d.IDX.Client.Actors), Email: d.Email, Queue: queued.NewQueue(d.Jobs), AppURL: cfg.AppURL, StaffEmail: cfg.StaffEmail,
			}),
			organizations.New(organizations.Deps{DB: queries, Authz: az, Audit: audit}),
			reports.New(reports.Deps{
				DB: queries, Audit: audit, Queue: queued.NewQueue(d.Jobs), Email: d.Email,
				Limit: respondents.NewReportLimit(), AppURL: cfg.AppURL, Staff: cfg.StaffIDs, StaffEmail: cfg.StaffEmail,
			}),
			responseOps,
			results.New(results.Deps{DB: queries, Authz: az, Audit: audit, Responses: responseOps}),
			tags.New(tags.Deps{DB: queries, Authz: az}),
			transfers.New(transfers.Deps{
				DB: queries, Authz: az, Audit: audit, Accounts: identityx.NewAccounts(d.IDX.Client.Actors), Queue: queued.NewQueue(d.Jobs),
			}),
			unfinished.New(unfinished.Deps{DB: queries, People: people, Limit: respondents.NewLimit(), Files: fileOps}),
			webhooks.New(webhooks.Deps{
				DB: queries, Authz: az, Audit: audit, Events: events, Trusted: trusted, Client: trusted.NewClient(webhookTimeout), Secret: []byte(cfg.EncryptionKey),
			}),
		)

		err = d.Jobs.Start(srv, audit)
		if err != nil {
			return err
		}
		chains, err := d.Chains(keys.Primitives(d.IDX.Auth))
		if err != nil {
			return err
		}
		if cfg.LegalAcceptanceRequired {
			err = httpserver.AddGuards(chains, identityx.LegalGuard(errs.ErrLegalAcceptanceOverdue, accounts.OpenPastDeadline...))
			if err != nil {
				return err
			}
		}
		err = httpserver.AddGuards(chains, respondents.Guard(d.IDX.Auth.JWT))
		if err != nil {
			return err
		}
		openapi.Mount(r, srv, chains)
		return nil
	}
}
