// Package audit records who did what. For now it writes to the normal logs.
package audit

import (
	"context"
	"log/slog"

	"payssage/internal/authz"

	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// Log records an action with its caller: a person, a wallet key, or Payssage
// itself.
func Log(ctx context.Context, action string, attrs ...any) {
	kind, id := "payssage", ""
	key := authz.Key(ctx)
	ident, err := idx.RequireIdentity(ctx)
	switch {
	case key != nil:
		kind, id = "wallet_key", key.ID.String()
	case err == nil:
		kind, id = "actor", ident.Sub.ID.String()
	}
	telemetry.Log().InfoContext(ctx, "audit", append([]any{
		slog.String("action", action), slog.String("by", kind), slog.String("by_id", id),
	}, attrs...)...)
}
