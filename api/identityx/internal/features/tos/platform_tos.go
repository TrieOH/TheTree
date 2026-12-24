package tos

import (
	"IdentityX/internal/cachetags"
	"IdentityX/internal/sqlc"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
)

//go:embed platform_tos.html
var embeddedPlatformTos string

// EmbeddedPlatformTos returns the embedded platform Terms of Service document.
func EmbeddedPlatformTos() string {
	return strings.TrimSpace(embeddedPlatformTos)
}

// SyncPlatformTos upserts the embedded platform Terms of Service
// (idempotently). The first run creates v1; later runs bump the version and
// enqueue change notifications only when the content changed. Startup does not
// call it while the embedded document is placeholder text.
func (o *Operations) SyncPlatformTos(ctx context.Context) error {
	return o.SyncPlatformTosWith(ctx, EmbeddedPlatformTos())
}

// SyncPlatformTosWith is the parameterized form of SyncPlatformTos, allowing
// tests to exercise version bumps and notification fan-out.
func (o *Operations) SyncPlatformTosWith(ctx context.Context, content string) error {
	err := validContent(content)
	if err != nil {
		return fmt.Errorf("sync platform tos: %w", err)
	}

	current, err := o.DB.GetCurrentTos(ctx, nil)
	switch {
	case errors.Is(err, database.ErrNotFound):
		created, createErr := o.DB.InsertTos(ctx, sqlc.InsertTosParams{
			Version:     1,
			Content:     content,
			EffectiveAt: time.Now().Add(noticePeriod),
		})
		if createErr != nil {
			return fmt.Errorf("create platform tos: %w", createErr)
		}
		err = o.Notifier.NotifyUpdate(ctx, nil, created)
		if err != nil {
			return fmt.Errorf("notify platform tos v1: %w", err)
		}
		httpcache.Purge(ctx, cachetags.PlatformTos())
		return nil
	case err != nil:
		return fmt.Errorf("get current platform tos: %w", err)
	}

	if current.Content == content {
		return nil
	}

	updated, err := o.DB.UpdateTosBumpVersion(ctx, sqlc.UpdateTosBumpVersionParams{
		Content: content, EffectiveAt: time.Now().Add(noticePeriod),
	})
	if err != nil {
		return fmt.Errorf("update platform tos: %w", err)
	}
	err = o.Notifier.NotifyUpdate(ctx, nil, updated)
	if err != nil {
		return fmt.Errorf("notify platform tos update: %w", err)
	}
	httpcache.Purge(ctx, cachetags.PlatformTos())
	return nil
}
