package jobs

import (
	"context"

	"IdentityX/internal/cachetags"
)

// workPurgeCache does nothing: cache.purge is work for the Worker in front of
// the container, which takes it off the queue. In-process there is no edge
// cache.
func workPurgeCache(context.Context, cachetags.PurgeArgs) error { return nil }
