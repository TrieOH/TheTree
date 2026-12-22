package jobs

import (
	"context"
	"log/slog"
	"time"

	"IdentityX/internal/features/legal_documents"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/telemetry"
)

// CleanupLegalAcceptancesArgs applies the retention of deleted accounts'
// acceptances: the IP and user agent go first, the record later.
type CleanupLegalAcceptancesArgs struct{}

func (CleanupLegalAcceptancesArgs) Kind() string { return "cleanup_legal_acceptances" }

type CleanupLegalAcceptancesWorker struct {
	acceptances ports.LegalRetention
	now         func() time.Time
}

func NewCleanupLegalAcceptancesWorker(acceptances ports.LegalRetention) *CleanupLegalAcceptancesWorker {
	return &CleanupLegalAcceptancesWorker{acceptances: acceptances, now: time.Now}
}

func (w *CleanupLegalAcceptancesWorker) Work(ctx context.Context, _ CleanupLegalAcceptancesArgs) error {
	clientInfoBefore, recordBefore := legal_documents.RetentionCutoffs(w.now())
	deleted, err := w.acceptances.DeleteExpired(ctx, recordBefore)
	if err != nil {
		return err
	}
	cleared, err := w.acceptances.ForgetClients(ctx, clientInfoBefore)
	if err != nil {
		return err
	}
	if deleted > 0 || cleared > 0 {
		telemetry.Log().InfoContext(ctx, "applied the retention of legal acceptances",
			slog.Int64("deleted", deleted), slog.Int64("clients_cleared", cleared))
	}
	return nil
}
