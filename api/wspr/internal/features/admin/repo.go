package admin

import (
	"wspr/errs"
	"wspr/internal/sqlc"
	"wspr/ports"

	"github.com/TrieOH/ts/kit/database"
)

// Repo is the admin feature's storage, over the queries in
// db/queries/admin.sql.
type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.AdminRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrAdminNotFound)}
}
