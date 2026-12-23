package db

import (
	"os"
	"strings"
	"testing"
)

// sqlc reads the queries as Postgres does. SQLite must take every one of them too.
func TestQueriesOnSQLite(t *testing.T) {
	d, err := Open(t.Context(), "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("queries.sql.go")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for i, q := range strings.Split(string(b), "`") {
		if i%2 == 0 || !strings.HasPrefix(q, "-- name: ") {
			continue
		}
		n++
		if _, err := d.write.PrepareContext(t.Context(), q); err != nil {
			t.Errorf("%s: %v", strings.SplitN(q, "\n", 2)[0], err)
		}
	}
	if n < 290 {
		t.Fatalf("read only %d queries", n)
	}
}
