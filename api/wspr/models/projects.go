package models

import (
	"time"
	"uuid"
)

type Project struct {
	ID        uuid.UUID `json:"id"`
	Owner     string    `db:",optional"    json:"owner"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateProjectInput struct {
	Slug string `json:"slug" validate:"required"`
}

type Environment struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	// Version goes up on every write to the environment.
	Version   int64     `json:"version"`
	Role      Role      `db:",optional"    json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// Managed is e as whoever manages its project sees it. Only a project's owner
// reaches its environments so far, and an owner manages all of them.
func (e Environment) Managed() Environment {
	e.Role = RoleManage
	return e
}

type CreateEnvironmentInput struct {
	Slug string `json:"slug" validate:"required"`
}

type EnvironmentRef struct {
	Owner, Project, Environment string
}

// Role is what a caller may do in an environment. Each one includes those
// before it.
type Role string

const (
	RoleRead   Role = "read"
	RoleWrite  Role = "write"
	RoleManage Role = "manage"
)

func (r Role) rank() int {
	switch r {
	case RoleRead:
		return 1
	case RoleWrite:
		return 2
	case RoleManage:
		return 3
	default:
		return 0
	}
}

// Includes reports whether r allows everything needed does. An unknown role
// includes nothing and is included by nothing.
func (r Role) Includes(needed Role) bool {
	return needed.rank() > 0 && r.rank() >= needed.rank()
}
