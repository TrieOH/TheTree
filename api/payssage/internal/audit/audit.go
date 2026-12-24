// Package audit records who did what. For now it writes to the normal logs.
package audit

import (
	"context"
	"log/slog"

	"payssage/internal/authz"

	"github.com/TrieOH/ts/kit/telemetry"
)

// Log records an action with its caller: a person, a wallet key, or Payssage
// itself.
func Log(ctx context.Context, action string, attrs ...any) {
	kind, id := authz.Caller(ctx)
	telemetry.Log().InfoContext(ctx, "audit", append([]any{
		slog.String("action", action), slog.String("by", kind), slog.String("by_id", id),
	}, attrs...)...)
}
