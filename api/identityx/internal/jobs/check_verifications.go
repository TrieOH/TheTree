package jobs

import (
	"context"

	"IdentityX/internal/audit"
	"IdentityX/internal/features/verification"
)

// CheckVerificationsArgs looks at every project's verification again: it
// starts graces, reminds owners of the ones that end soon, and warns those
// whose project is filling up.
type CheckVerificationsArgs struct{}

func (CheckVerificationsArgs) Kind() string { return "verifications.check" }

type CheckVerificationsWorker struct {
	verification *verification.Operations
}

func NewCheckVerificationsWorker(verifications *verification.Operations) *CheckVerificationsWorker {
	return &CheckVerificationsWorker{verification: verifications}
}

func (w *CheckVerificationsWorker) Work(ctx context.Context, _ CheckVerificationsArgs) error {
	return w.verification.RunDaily(audit.AsSystem(ctx))
}
