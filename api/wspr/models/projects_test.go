package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRoleIncludes(t *testing.T) {
	order := []Role{RoleRead, RoleWrite, RoleManage}
	for i, have := range order {
		for j, needed := range order {
			assert.Equal(t, i >= j, have.Includes(needed), "%s includes %s", have, needed)
		}
	}
	assert.False(t, Role("").Includes(RoleRead))
	assert.False(t, Role("owner").Includes(RoleRead))
	assert.False(t, RoleManage.Includes(Role("typo")))
	assert.False(t, Role("").Includes(Role("")))
}
