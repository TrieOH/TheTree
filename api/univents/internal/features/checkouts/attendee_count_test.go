package checkouts_test

import (
	"context"
	"testing"
	"uuid"

	"net/http"
	"univents/models"
)

// TestAttendeeCount_CountsConfirmedOnly pins the count semantics: only
// confirmed (paid) registrations count; pending reservations and
// cancelled/expired rows do not.
func TestAttendeeCount_CountsConfirmedOnly(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()

	fs.Registration(fx.Ticket, uuid.New(), models.RegistrationStatusConfirmed)
	fs.Registration(fx.Ticket, uuid.New(), models.RegistrationStatusConfirmed)
	fs.Registration(fx.Ticket, uuid.New(), models.RegistrationStatusConfirmed)
	fs.Registration(fx.Ticket, uuid.New(), models.RegistrationStatusPending)
	fs.Registration(fx.Ticket, uuid.New(), models.RegistrationStatusCancelled)
	fs.Registration(fx.Ticket, uuid.New(), models.RegistrationStatusExpired)

	count, err := ops.GetEditionAttendeeCount(context.Background(), fx.Edition.ID)
	if err != nil {
		t.Fatalf("AttendeeCount: %v", err)
	}
	if count != 3 {
		t.Fatalf("count = %d, want 3 (confirmed only)", count)
	}
}

// TestAttendeeCount_OtherEditionExcluded pins edition scoping: registrations
// of a sibling edition never leak into the count.
func TestAttendeeCount_OtherEditionExcluded(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()
	other := fs.Store()

	fs.Registration(fx.Ticket, uuid.New(), models.RegistrationStatusConfirmed)
	fs.Registration(other.Ticket, uuid.New(), models.RegistrationStatusConfirmed)
	fs.Registration(other.Ticket, uuid.New(), models.RegistrationStatusConfirmed)

	count, err := ops.GetEditionAttendeeCount(context.Background(), fx.Edition.ID)
	if err != nil {
		t.Fatalf("AttendeeCount: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1 (sibling edition excluded)", count)
	}
}

// TestAttendeeCount_EmptyEditionIsZero pins that an edition with no
// confirmed registrations is 0, not an error.
func TestAttendeeCount_EmptyEditionIsZero(t *testing.T) {
	ops, fs := newOps(t, nil)
	fx := fs.Store()

	count, err := ops.GetEditionAttendeeCount(context.Background(), fx.Edition.ID)
	if err != nil {
		t.Fatalf("AttendeeCount: %v", err)
	}
	if count != 0 {
		t.Fatalf("count = %d, want 0", count)
	}
}

// TestAttendeeCount_UnknownEditionNotFound pins the 404 contract: the count
// read exists, the edition does not.
func TestAttendeeCount_UnknownEditionNotFound(t *testing.T) {
	ops, fs := newOps(t, nil)
	fs.Store()

	_, err := ops.GetEditionAttendeeCount(context.Background(), uuid.New())
	if err == nil || statusOf(err) != http.StatusNotFound {
		t.Fatalf("err = %v, want NOT_FOUND", err)
	}
}
