package db

import (
	"testing"
	"time"
)

// Every kind of write is told of, and only once a read sees it.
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
	quiet := d.Changed()
	var got int
	_ = d.QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(&got)
	select {
	case <-quiet:
		t.Fatal("a read is told of as a write")
	case <-time.After(50 * time.Millisecond):
	}
}
