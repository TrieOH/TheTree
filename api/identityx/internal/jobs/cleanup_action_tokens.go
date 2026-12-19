package jobs

import (
	"context"

	"IdentityX/internal/tokens"
	"IdentityX/ports"
)

// CleanupActionTokensArgs sweeps expired single-use action tokens and expired
// email-change requests (pending or completed) so those tables stay bounded. Runs on the
// same periodic schedule as the blacklist cleanup.
type CleanupActionTokensArgs struct{}

func (CleanupActionTokensArgs) Kind() string { return "cleanup_action_tokens" }

type CleanupActionTokensWorker struct {
	actionTokens *tokens.ActionTokenManager
	emailChanges ports.EmailChangeRepo
}

func NewCleanupActionTokensWorker(actionTokens *tokens.ActionTokenManager, emailChanges ports.EmailChangeRepo) *CleanupActionTokensWorker {
	return &CleanupActionTokensWorker{
		actionTokens: actionTokens,
		emailChanges: emailChanges,
	}
}

func (w *CleanupActionTokensWorker) Work(ctx context.Context, _ CleanupActionTokensArgs) error {
	err := w.actionTokens.DeleteExpired(ctx)
	if err != nil {
		return err
	}
	if w.emailChanges != nil {
		return w.emailChanges.DeleteExpired(ctx)
	}
	return nil
}
