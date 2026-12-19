package emails_test

import (
	"strings"
	"testing"

	"IdentityX/internal/emails"
	"IdentityX/models"
)

func TestRenderInvitationTemplates(t *testing.T) {
	cases := []struct {
		name       string
		targetKind models.InvitationTargetKind
		wantPhrase string
	}{
		{name: "organization", targetKind: models.InvitationTargetKindOrganization, wantPhrase: "organization"},
		{name: "project", targetKind: models.InvitationTargetKindProject, wantPhrase: "project"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subj, body, err := emails.RenderInvitation(emails.SendInvitationEmailArgs{
				TargetKind:    tc.targetKind,
				TargetName:    "Acme Labs",
				Role:          models.InvitationRoleAdmin,
				ToEmail:       "alice@example.com",
				Token:         "raw-token-123",
				InviterHandle: "bob",
				AppURL:        "https://app.trieoh.com/",
				AppName:       "TrieOH",
				ExpiryDays:    7,
			})
			if err != nil {
				t.Fatalf("RenderInvitation(%s): %v", tc.name, err)
			}
			if !strings.Contains(subj, "Acme Labs") {
				t.Fatalf("subject missing target name: %q", subj)
			}
			wantURL := "https://app.trieoh.com/invite?token=raw-token-123"
			if !strings.Contains(body, wantURL) {
				t.Fatalf("body missing invite URL %q", wantURL)
			}
			if !strings.Contains(body, tc.wantPhrase) {
				t.Fatalf("body missing phrase %q", tc.wantPhrase)
			}
			if !strings.Contains(body, "@bob") {
				t.Fatalf("body missing inviter handle")
			}
		})
	}
}
