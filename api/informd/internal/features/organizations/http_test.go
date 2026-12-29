package organizations_test

import (
	"net/http"
	"testing"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestOrganizations(t *testing.T) {
	w := api.New(t)
	id := w.Call("POST", "/organizations", api.Object{"name": "TrieOH"}).ID()
	org := "/organizations/" + id
	admin, member := w.Joined(org, "admin"), w.Joined(org, "member")

	w.CallAs(member, "PATCH", org, api.Object{"name": "Mine"}).Is(http.StatusForbidden)
	w.CallAs(admin, "PATCH", org, api.Object{"name": ""}).Problem(http.StatusBadRequest, "validation")
	var renamed models.Organization
	w.CallAs(admin, "PATCH", org, api.Object{"name": "New"}).Into(http.StatusOK, &renamed)
	var mine struct{ Items []models.Organization }
	w.CallAs(member, "GET", "/organizations", nil).Into(http.StatusOK, &mine)
	if renamed.Name != "New" || len(mine.Items) != 1 || mine.Items[0] != renamed {
		t.Errorf("renamed = %+v, listed %+v", renamed, mine.Items)
	}
	w.CallAs(member, "GET", org+"/audit-log", nil).Is(http.StatusForbidden)
}
