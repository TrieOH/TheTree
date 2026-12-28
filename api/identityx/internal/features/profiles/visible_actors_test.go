package profiles_test

import (
	"strings"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup"

	"github.com/jackc/pgx/v5"
)

// TestVisibleActorsIsInlined pins what keeps reading a profile fast: Postgres
// puts visible_actors inside the query, so it only looks at the actor asked
// for. A small change to the function, like VOLATILE or a second statement,
// would make it list every visible actor first, and nothing else would tell.
func TestVisibleActorsIsInlined(t *testing.T) {
	pool := testsetup.New(t).Pool
	rows, err := pool.Query(t.Context(),
		`EXPLAIN SELECT v.id FROM visible_actors($1, NULL, 'human') v WHERE v.id = $2`, uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if plan := strings.Join(lines, "\n"); strings.Contains(plan, "Function Scan") {
		t.Errorf("visible_actors runs on its own, for every actor:\n%s", plan)
	}
}
