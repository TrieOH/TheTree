package badges_test

import (
	"errors"
	"testing"
	"uuid"

	"univents/errs"
	"univents/internal/testseed"
	"univents/models"
)

func TestCreateBadgeTemplate_RejectsInvalidStaffScope(t *testing.T) {
	w := testseed.New(t)
	event := w.Event()
	edition := w.Edition(event)
	for name, tc := range map[string]struct {
		origin     models.BadgeTemplateOrigin
		ticketType *uuid.UUID
		want       error
	}{
		"staff with ticket type": {models.BadgeTemplateOriginStaff, &w.Ticket(edition, 0, nil).ID, errs.ErrStaffTemplateWithTicketType},
		"unknown origin":         {"", nil, errs.ErrInvalidBadgeOrigin},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := w.Badges.CreateBadgeTemplate(testseed.As(event.OwnerID), models.CreateBadgeTemplateInput{
				EditionID: edition.ID, TicketTypeID: tc.ticketType, Origin: &tc.origin, Name: "Staff", DesignData: map[string]any{},
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCreateBadgeTemplate_AcceptsStaffScope(t *testing.T) {
	w := testseed.New(t)
	event := w.Event()

	got, err := w.Badges.CreateBadgeTemplate(testseed.As(event.OwnerID), models.CreateBadgeTemplateInput{
		EditionID: w.Edition(event).ID, Origin: new(models.BadgeTemplateOriginStaff), Name: "Staff", DesignData: map[string]any{"a": 1},
	})
	if err != nil {
		t.Fatalf("CreateBadgeTemplate: %v", err)
	}
	if got.Origin == nil || *got.Origin != models.BadgeTemplateOriginStaff || string(got.DesignData) != `{"a": 1}` {
		t.Errorf("template = %+v, want the staff scope and the design kept", got)
	}
}

func TestUpdateBadgeTemplate_KeepsWhatIsLeftOut(t *testing.T) {
	w := testseed.New(t)
	event := w.Event()
	edition := w.Edition(event)
	for name, tc := range map[string]struct {
		name       *string
		design     *map[string]any
		wantName   string
		wantDesign string
	}{
		"name only":   {new("New Name"), nil, "New Name", `{"bg": "#fff"}`},
		"design only": {nil, &map[string]any{"new": 2}, "Old Name", `{"new": 2}`},
		"both":        {new("New Name"), &map[string]any{"new": 2}, "New Name", `{"new": 2}`},
		"nothing":     {nil, nil, "Old Name", `{"bg": "#fff"}`},
	} {
		t.Run(name, func(t *testing.T) {
			tpl := template(t, w, edition, "Old Name", forTicket(w.Ticket(edition, 0, nil)))
			got, err := w.Badges.UpdateBadgeTemplate(testseed.As(event.OwnerID), models.UpdateBadgeTemplateInput{
				TemplateID: tpl.ID, Name: tc.name, DesignData: tc.design,
			})
			if err != nil {
				t.Fatalf("UpdateBadgeTemplate: %v", err)
			}
			if got.ID != tpl.ID || got.Name != tc.wantName || string(got.DesignData) != tc.wantDesign {
				t.Errorf("got %q %s, want %q %s", got.Name, got.DesignData, tc.wantName, tc.wantDesign)
			}
		})
	}
}
