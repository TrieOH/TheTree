package orgs

import (
	"testing"

	"payssage/internal/openapi"
	"payssage/models"

	"github.com/TrieOH/ts/kit/validator"
)

// An organization's owner only changes by handing it over: nobody is invited as one.
func TestAddOrganizationMemberRequestRole(t *testing.T) {
	for role, allowed := range map[models.OrganizationRole]bool{
		models.OrganizationRoleMember:  true,
		models.OrganizationRoleFinance: true,
		models.OrganizationRoleAdmin:   true,
		models.OrganizationRoleOwner:   false,
	} {
		err := validator.Validate(openapi.AddOrganizationMemberRequest{ActorEmail: "user@example.com", Role: role})
		if (err == nil) != allowed {
			t.Errorf("role %q: err = %v, want allowed = %t", role, err, allowed)
		}
	}
}
