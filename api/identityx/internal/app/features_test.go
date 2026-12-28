package app

import (
	"strings"
	"testing"

	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/verification"
)

// TestBuildRefusesAHalfWiredFeature — a nil audit log records nothing, and a
// nil verification hears of nothing, so forgetting one must not go unnoticed.
func TestBuildRefusesAHalfWiredFeature(t *testing.T) {
	log, verifications := audit_log.NewLog(nil, nil), verification.New(verification.Deps{})
	for lacks, deps := range map[string]projects.Deps{
		"Audit":        {Verification: verifications},
		"Verification": {Audit: log},
	} {
		err := (&Features{Projects: projects.New(deps)}).requireWiring()
		if err == nil || !strings.Contains(err.Error(), "Projects feature lacks "+lacks) {
			t.Fatalf("err = %v, want it to name the feature and %s", err, lacks)
		}
	}
	err := (&Features{Projects: projects.New(projects.Deps{Audit: log, Verification: verifications})}).requireWiring()
	if err != nil {
		t.Fatalf("with all: %v", err)
	}
}
