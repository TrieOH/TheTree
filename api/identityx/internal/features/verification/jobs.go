package verification

import (
	"context"

	"IdentityX/internal/features/audit_log"

	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("verifications.check", o.Check)}
}

// Check starts graces, reminds the owners of those that end soon, and warns
// the ones whose project is filling up.
func (o *Operations) Check(ctx context.Context) error { return o.RunDaily(audit_log.AsSystem(ctx)) }
