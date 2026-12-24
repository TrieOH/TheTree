package badges_test

import (
	"context"
	"testing"
	"uuid"

	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"
)

// template creates a badge template of an edition: the default one, unless an
// edit narrows its scope.
func template(t *testing.T, w *testseed.World, edition *models.Edition, name string, edits ...func(*sqlc.CreateBadgeTemplateParams)) *models.BadgeTemplate {
	t.Helper()
	in := sqlc.CreateBadgeTemplateParams{EditionID: edition.ID, Name: name, DesignData: []byte(`{"bg": "#fff"}`)}
	for _, edit := range edits {
		edit(&in)
	}
	tpl, err := w.DB.CreateBadgeTemplate(context.Background(), in)
	if err != nil {
		t.Fatalf("create badge template: %v", err)
	}
	return tpl
}

func forStaff(in *sqlc.CreateBadgeTemplateParams) { in.Origin = new(models.BadgeTemplateOriginStaff) }

func forTicket(ticket *models.TicketType) func(*sqlc.CreateBadgeTemplateParams) {
	return func(in *sqlc.CreateBadgeTemplateParams) { in.TicketTypeID = &ticket.ID }
}

// ticketBadge gives a user a confirmed ticket and its badge.
func ticketBadge(t *testing.T, w *testseed.World, ticket *models.TicketType, userID uuid.UUID) *models.BadgeEmission {
	t.Helper()
	return emit(t, w, w.Registration(ticket, userID, models.RegistrationStatusConfirmed))
}

func emit(t *testing.T, w *testseed.World, reg *models.Registration) *models.BadgeEmission {
	t.Helper()
	emission, err := w.Badges.EmitForConfirmedRegistration(context.Background(), reg.ID)
	if err != nil {
		t.Fatalf("EmitForConfirmedRegistration: %v", err)
	}
	return emission
}

// staffBadge gives a user the badge of an edition's staff.
func staffBadge(t *testing.T, w *testseed.World, edition *models.Edition, userID uuid.UUID) *models.BadgeEmission {
	t.Helper()
	emission, err := w.DB.UpsertBadgeEmission(context.Background(), sqlc.UpsertBadgeEmissionParams{EditionID: edition.ID, UserID: userID, Origin: models.BadgeEmissionOriginStaff})
	if err != nil {
		t.Fatalf("emit staff badge: %v", err)
	}
	return emission
}

func emissions(w *testseed.World) int64 {
	return testseed.Read[int64](w, "SELECT count(*) FROM badge_emissions")
}

func wantTemplate(t *testing.T, got *uuid.UUID, want *models.BadgeTemplate) {
	t.Helper()
	switch {
	case want == nil && got != nil:
		t.Errorf("template = %s, want none (placeholder)", *got)
	case want != nil && (got == nil || *got != want.ID):
		t.Errorf("template = %v, want %q (%s)", got, want.Name, want.ID)
	}
}
