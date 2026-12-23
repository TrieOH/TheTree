package ports

import (
	"context"
	"univents/models"
)

// WsTokenRepo persists one-time WebSocket handshake tokens stored as SHA-256
// hashes.
type WsTokenRepo interface {
	Create(ctx context.Context, toCreate *models.WsToken) (*models.WsToken, error)
	// Consume atomically marks an unused, unexpired token as used, returning
	// (nil, nil) if missing, already used, or expired.
	Consume(ctx context.Context, tokenHash string) (*models.WsToken, error)
}
