package db

import (
	"cmp"
	"testing"
	"time"
)

// Every kind of write is told of, and only once a read sees it. One that changes nothing a page shows is not.
func TestChangedTellsOfAWriteOnceItIsThere(t *testing.T) {
	ctx := t.Context()
	d, err := Open(ctx, "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.ExecContext(ctx, "CREATE TABLE t (x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	n := 0
	for name, write := range map[string]func() error{
		"a statement": func() error { _, err := d.ExecContext(ctx, "INSERT INTO t VALUES (1)"); return err },
		"one that gives a row": func() error {
			row := d.QueryRowContext(ctx, "INSERT INTO t VALUES (1) RETURNING x")
			time.Sleep(20 * time.Millisecond)
			var x int
			return row.Scan(&x)
		},
		"a transaction": func() error {
			return d.Tx(ctx, func(tx *Tx) error { _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)"); return err })
		},
	} {
		changed, wrote := d.Changed(), make(chan error, 1)
		go func() { wrote <- write() }()
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: nothing said", name)
		}
		n++
		var got int
		if err := d.QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(&got); err != nil || got != n {
			t.Fatalf("%s: %d rows are read, want %d (%v)", name, got, n, err)
		}
		if err := <-wrote; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.ExecContext(ctx, "CREATE TABLE jobs (x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	const job = "-- name: AddJob :exec\nINSERT INTO jobs VALUES (1)"
	for name, do := range map[string]func() error{
		"a read":              func() error { return d.QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(new(int)) },
		"no row":              func() error { _, err := d.ExecContext(ctx, "UPDATE t SET x = 2 WHERE x = 3"); return err },
		"a job":               func() error { _, err := d.ExecContext(ctx, job); return err },
		"a job that is given": func() error { return d.QueryRowContext(ctx, job+" RETURNING x").Scan(new(int)) },
		"no row and a job": func() error {
			return d.Tx(ctx, func(tx *Tx) error {
				_, err := tx.ExecContext(ctx, "DELETE FROM t WHERE x = 3")
				_, err2 := tx.ExecContext(ctx, job)
				return cmp.Or(err, err2, tx.QueryRowContext(ctx, job+" RETURNING x").Scan(new(int)))
			})
		},
	} {
		quiet := d.Changed()
		if err := do(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-quiet:
			t.Fatalf("%s is told of as news", name)
		case <-time.After(50 * time.Millisecond):
		}
	}
}
