package organizations_test

import (
	"net/http"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestOrganizationMembers(t *testing.T) {
	w := api.New(t)
	id := w.Call("POST", "/organizations", api.Object{"name": "TrieOH"}).ID()
	org := "/organizations/" + id
	admin, other, member, stranger := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	w.Join(id, admin, "admin")
	w.Join(id, other, "admin")
	w.Join(id, member, "member")

	w.CallAs(stranger, "GET", org, nil).Is(http.StatusNotFound)
	w.CallAs(member, "GET", org, nil).Is(http.StatusOK)
	w.CallAs(member, "PATCH", org, api.Object{"name": "Mine"}).Is(http.StatusForbidden)
	w.CallAs(admin, "PATCH", org, api.Object{"name": "New"}).Is(http.StatusOK)

	role := func(who uuid.UUID, of uuid.UUID, to string) api.Answer {
		return w.CallAs(who, "PATCH", org+"/members/"+of.String(), api.Object{"role": to})
	}
	role(admin, member, "admin").Is(http.StatusOK)
	role(admin, member, "member").Is(http.StatusForbidden) // an admin now: only the owner changes one
	role(admin, admin, "member").Problem(http.StatusConflict, "own-membership")
	role(w.Owner, member, "member").Is(http.StatusOK)
	role(admin, w.Owner, "member").Problem(http.StatusConflict, "organization-owner-stays")
	role(w.Owner, member, "owner").Problem(http.StatusBadRequest, "validation")
	role(w.Owner, stranger, "member").Is(http.StatusNotFound)

	w.CallAs(admin, "DELETE", org+"/members/"+other.String(), nil).Is(http.StatusForbidden)
	w.Call("DELETE", org+"/members/"+other.String(), nil).Is(http.StatusNoContent)
	w.CallAs(member, "POST", org+"/leave", nil).Is(http.StatusNoContent)
	w.Call("POST", org+"/leave", nil).Problem(http.StatusConflict, "organization-owner-stays")
	w.CallAs(member, "GET", org, nil).Is(http.StatusNotFound)

	log := w.AuditLog(w.Owner, org+"/audit-log")
	if e := api.Entry(t, log, models.AuditOrganizationMemberRemoved); *e.ActorID != member || *e.TargetID != member {
		t.Errorf("leaving = %+v", e)
	}
	w.CallAs(member, "GET", org+"/audit-log", nil).Is(http.StatusNotFound)
}
