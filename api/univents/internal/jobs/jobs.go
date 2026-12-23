// Package jobs registers Univents' background job handlers, which live under
// their respective features. Univents has no periodic jobs; delayed jobs are
// enqueued with EnqueueAfter.
package jobs

import (
	badges "univents/internal/features/badges/jobs"
	certs "univents/internal/features/certifications/jobs"
	checkouts "univents/internal/features/checkouts/jobs"
	"univents/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

type Deps struct {
	Certs            ports.CertificationRepo
	BadgeEmissions   ports.BadgeEmissionRepo
	Editions         ports.EditionRepo
	Events           ports.EventRepo
	Purchases        ports.PurchaseRepo
	Registrations    ports.RegistrationRepo
	ProductPurchases ports.ProductPurchaseRepo
	TicketTypes      ports.TicketTypeRepo
	Email            *email.Client
	Notifier         checkouts.Notifier
	Tx               database.TxRunner
	AppURL           string
	HmacSecret       string
}

func Registry(d Deps) *libjobs.Registry {
	reg := libjobs.NewRegistry()
	libjobs.Register(reg, certs.NewGrantCertsWorker(d.Certs, d.Editions, d.Events, d.Email, d.AppURL, d.HmacSecret).Work)
	libjobs.Register(reg, certs.NewGrantCertsForOccurrenceWorker(d.Certs, d.Editions, d.Events, d.Email, d.AppURL, d.HmacSecret).Work)
	libjobs.Register(reg, checkouts.NewExpirePurchaseWorker(d.Purchases, d.Registrations, d.ProductPurchases, d.Notifier, d.Tx).Work)
	libjobs.Register(reg, badges.NewSendBadgeEmailWorker(d.Registrations, d.BadgeEmissions, d.Editions, d.Events, d.Email, d.AppURL).Work)
	libjobs.Register(reg, checkouts.NewSendGiftEmailWorker(d.Registrations, d.Editions, d.Events, d.TicketTypes, d.Email, d.AppURL).Work)
	// TODO: schedule GrantCertsForEdition on edition end and GrantCertsForOccurrence on occurrence end
	return reg
}
