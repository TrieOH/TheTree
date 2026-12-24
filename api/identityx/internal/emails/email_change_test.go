package emails

import (
	"context"
	"strings"
	"testing"
	"uuid"

	"IdentityX/models"

	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func TestRenderEmailChangeTemplates(t *testing.T) {
	oldArgs := SendEmailChangeArgs{
		Target:      EmailChangeTargetOld,
		ToEmail:     "old@example.com",
		OldEmail:    "old@example.com",
		NewEmail:    "new@example.com",
		Token:       "old-secret-token",
		BaseDomain:  "https://idx.trieoh.com/",
		AppName:     "TrieOH",
		ExpiryHours: 24,
	}
	subj, body, err := RenderEmailChange(oldArgs)
	if err != nil {
		t.Fatalf("RenderEmailChange(old): %v", err)
	}
	if !strings.Contains(subj, "TrieOH") {
		t.Fatalf("old subject missing app name: %q", subj)
	}
	wantOldURL := "https://idx.trieoh.com/confirm-email-change?token=old-secret-token"
	if !strings.Contains(body, wantOldURL) || !strings.Contains(body, "new@example.com") {
		t.Fatalf("old body missing expected URL or new email")
	}

	newArgs := SendEmailChangeArgs{
		Target:      EmailChangeTargetNew,
		ToEmail:     "new@example.com",
		OldEmail:    "old@example.com",
		NewEmail:    "new@example.com",
		Token:       "new-secret-token",
		BaseDomain:  "https://tenant.example.com",
		AppName:     "Tenant App",
		ExpiryHours: 24,
	}
	subj, body, err = RenderEmailChange(newArgs)
	if err != nil {
		t.Fatalf("RenderEmailChange(new): %v", err)
	}
	if !strings.Contains(subj, "Tenant App") {
		t.Fatalf("new subject missing app name: %q", subj)
	}
	wantNewURL := "https://tenant.example.com/confirm-email-change?token=new-secret-token"
	if !strings.Contains(body, wantNewURL) || !strings.Contains(body, "old@example.com") {
		t.Fatalf("new body missing expected URL or old email")
	}
}

func TestSenderSendEmailChangeEnqueuesBothTargets(t *testing.T) {
	ctrl := mock.NewMockController(t)
	enq := mock.Mock[Enqueuer](ctrl)
	var captured []libjobs.Job
	_ = mock.When(enq.Enqueue(mock.AnyContext(), mock.Any[libjobs.Job]())).ThenAnswer(func(args []any) []any {
		captured = append(captured, args[1].(libjobs.Job))
		return []any{nil}
	})

	sender := NewSender(nil, "https://idx.trieoh.com", "TrieOH", enq)
	oldEmail := "alice@example.com"
	actor := &models.Actor{ID: uuid.New(), Email: &oldEmail}

	err := sender.SendEmailChange(context.Background(), actor, nil, "alice-new@example.com", "oldTok", "newTok")
	if err != nil {
		t.Fatalf("SendEmailChange(platform): %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(captured))
	}
	first := captured[0].(SendEmailChangeArgs)
	second := captured[1].(SendEmailChangeArgs)
	if first.Target != EmailChangeTargetOld || first.ToEmail != oldEmail || first.Token != "oldTok" || first.BaseDomain != "https://idx.trieoh.com" {
		t.Fatalf("unexpected first job: %+v", first)
	}
	if second.Target != EmailChangeTargetNew || second.ToEmail != "alice-new@example.com" || second.Token != "newTok" || second.BaseDomain != "https://idx.trieoh.com" {
		t.Fatalf("unexpected second job: %+v", second)
	}

	// Project actor resolves BaseDomain from project.Domain.
	captured = nil
	domain := new("tenant.example.com")
	proj := &models.Project{ID: uuid.New(), Name: "Tenant", Domain: domain}
	err = sender.SendEmailChange(context.Background(), actor, proj, "alice-new@example.com", "pOld", "pNew")
	if err != nil {
		t.Fatalf("SendEmailChange(project): %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 project jobs, got %d", len(captured))
	}
	if got := captured[0].(SendEmailChangeArgs).BaseDomain; got != "https://tenant.example.com" {
		t.Fatalf("project baseDomain = %q, want https://tenant.example.com", got)
	}
}
