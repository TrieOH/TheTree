package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"
)

type Project struct {
	ID uuid.UUID `json:"id"`
	// @ The owner's handle.
	// @example sophia
	Owner string `db:",optional" json:"owner"`
	// @example informd
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateProjectInput struct {
	// @example informd
	Slug values.Slug `json:"slug" validate:"required"`
}

type Environment struct {
	ID uuid.UUID `json:"id"`
	// @example prod
	Slug string `json:"slug"`
	// @ Goes up on every write to the environment.
	Version int64 `json:"version"`
	// @ What the caller may do in it. Each role includes the ones before it.
	Role      Role      `db:",optional"    json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// Derive gives the caller's role. Only a project's owner reaches its
// environments so far, and an owner manages all of them.
func (e *Environment) Derive() { e.Role = RoleManage }

type CreateEnvironmentInput struct {
	// @example prod
	Slug values.Slug `json:"slug" validate:"required"`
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
