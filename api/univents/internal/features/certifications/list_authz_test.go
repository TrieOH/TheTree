package certifications_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/internal/authz"
	certifications "univents/internal/features/certifications"
	"univents/models"
	"univents/ports"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

// TestListAuthz — the edition's certifications need staff, its emission
// errors admin; non-members get neither.
func TestListAuthz(t *testing.T) {
	cases := []struct {
		name       string
		role       models.EventMemberRole
		roleErr    error
		listCerts  bool
		listErrors bool
	}{
		{name: "non-member", roleErr: database.ErrNotFound},
		{name: "staff", role: models.EventMemberRoleStaff, listCerts: true},
		{name: "admin", role: models.EventMemberRoleAdmin, listCerts: true, listErrors: true},
		{name: "owner", role: models.EventMemberRoleOwner, listCerts: true, listErrors: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := mock.NewMockController(t)
			editionID, eventID := uuid.New(), uuid.New()
			certs := mock.Mock[ports.CertificationRepo](ctrl)
			editions := mock.Mock[ports.EditionRepo](ctrl)
			events := mock.Mock[ports.EventRepo](ctrl)
			mock.When(editions.GetByID(mock.AnyContext(), mock.Equal(editionID))).
				ThenReturn(&models.Edition{ID: editionID, EventID: eventID}, nil)
			mock.When(events.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Equal(eventID))).
				ThenReturn(tc.role, tc.roleErr)
			mock.When(certs.ListByEdition(mock.AnyContext(), mock.Equal(editionID))).
				ThenReturn([]models.Certification{{}}, nil)
			mock.When(certs.ListEmissionErrorsByEdition(mock.AnyContext(), mock.Equal(editionID))).
				ThenReturn([]models.CertEmissionError{{}}, nil)
			ops := certifications.New(certifications.Deps{Editions: editions, Certs: certs, Authz: authz.New(events)})

			list, err := ops.ListEditionCertifications(ownerCtx(), editionID)
			checkList(t, "certifications", tc.listCerts, len(list), err)
			emissionErrors, err := ops.ListCertificationEmissionErrors(ownerCtx(), editionID)
			checkList(t, "emission errors", tc.listErrors, len(emissionErrors), err)
		})
	}
}

func checkList(t *testing.T, what string, allowed bool, n int, err error) {
	t.Helper()
	if allowed && (err != nil || n != 1) {
		t.Errorf("%s: want 1 item, got %d, err %v", what, n, err)
	}
	if !allowed && (!errors.Is(err, libauthz.ErrInsufficientRole) || n != 0) {
		t.Errorf("%s: want insufficient role, got %d items, err %v", what, n, err)
	}
}
