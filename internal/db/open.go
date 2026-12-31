// Package db holds the schema, the sqlc queries, and the database they run on: one SQLite file, or Postgres by URL.
package db

//go:generate go tool sqlc generate

import (
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/Bochlab/guildhall/internal/clock"
)

// FileName is the SQLite database in the data directory.
const FileName = "guildhall.db"

// IsFile reports whether name is a file of the database in the data directory.
func IsFile(name string) bool {
	return name == lockName || name == FileName || strings.HasPrefix(name, FileName+"-")
}

// writeWait is how long a write waits for the one before it.
const writeWait = 10 * time.Second

// readers is how many reads run at once.
const readers = 4

// ErrBusy is a write that waited writeWait for another one to end.
var ErrBusy = errors.New("the database is busy: another write has held it for over 10 seconds; try again")

// DB is the database. One write runs at a time on either engine, so what a write transaction (Tx) has read stays true
// until it commits: that takes the place of row locks. Reads run beside it and see what was committed before them.
// It is a DBTX: a SELECT goes to the connections for reading, anything else to the one for writing. A write through DB
// inside a Tx waits for itself and fails with ErrBusy, so a Tx is kept short: no network, no file, no hashing.
type DB struct {
	read, write *sql.DB
	turn        chan struct{}             // held by the write transaction under way
	began       atomic.Pointer[time.Time] // when that one began
	postgres    bool
	schema      fs.FS
	dir         string // of the SQLite file
	name        string
	claims      claims
	hold        atomic.Pointer[hold] // of a Postgres this process serves from
	news        struct {
		sync.Mutex
		next chan struct{} // closed at the next write; nil while nobody waits
	}

	// Hook, for tests, sees every statement before it runs, and its error is the statement's. It also sees each write
	// transaction's "turn", before it asks for its turn, then its "begin", its "commit" or "rollback", and "committed"; "waits" and "waited"
	// around a wait for the one under way; and "claim NAME" for each try to claim a name.
	Hook func(ctx context.Context, query string) error
}

//go:embed schema/*.sql
var schemaFiles embed.FS

func init() {
	sqlite.MustRegisterScalarFunction("now", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
		return time.Now().UnixMicro(), nil
	})
	sqlite.MustRegisterDeterministicScalarFunction("strpos", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		s, ok := args[0].(string)
		sub, ok2 := args[1].(string)
		if !ok || !ok2 {
			return nil, nil
		}
		return int64(strings.Index(s, sub) + 1), nil
	})
}

// Open opens the Postgres at databaseURL, or without one the SQLite file in dir, made when it is not there. It does not
// make the tables (Migrate).
func Open(ctx context.Context, databaseURL, dir string) (*DB, error) {
	d := &DB{turn: make(chan struct{}, 1), postgres: databaseURL != "", dir: dir}
	d.schema, _ = fs.Sub(schemaFiles, "schema")
	if d.postgres {
		cfg, err := pgx.ParseConfig(databaseURL)
		if file := (*fs.PathError)(nil); errors.As(err, &file) {
			return nil, fmt.Errorf("a certificate file for the connection to Postgres cannot be read: %w", file)
		}
		if err != nil {
			return nil, errors.New("DATABASE_URL is not a Postgres address: it looks like postgres://user:password@host:5432/name?sslmode=verify-full") // never the URL, which holds a password
		}
		cfg.DialFunc = dial
		d.name = fmt.Sprintf("the Postgres database %s on %s", cfg.Database, net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))))
		// Each connection reads the CA's file again, so one that was renewed counts without a restart. CloudNativePG does
		// that every 83 days.
		trust := func(_ context.Context, c *pgx.ConnConfig) error {
			now, err := pgx.ParseConfig(databaseURL)
			if err != nil {
				return errors.New("the certificate files for the connection to Postgres cannot be read")
			}
			c.TLSConfig, c.Fallbacks = now.TLSConfig, now.Fallbacks
			return nil
		}
		d.write = stdlib.OpenDB(*cfg, stdlib.OptionBeforeConnect(func(ctx context.Context, c *pgx.ConnConfig) error {
			return cmp.Or(d.hold.Load().lose(), trust(ctx, c))
		}))
		ro := cfg.Copy()
		ro.RuntimeParams["default_transaction_read_only"] = "on"
		d.read = stdlib.OpenDB(*ro, stdlib.OptionBeforeConnect(trust))
	} else {
		file, err := filepath.Abs(filepath.Join(dir, FileName))
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, fmt.Errorf("the database file cannot be written: %w", err)
		}
		f.Close()
		d.name = "the SQLite file " + file
		dsn := (&url.URL{Scheme: "file", Path: file}).String() + "?_busy_timeout=10000&_foreign_keys=1&_time_integer_format=unix_micro&_dqs=0"
		// WAL lets reads run beside a write; FULL keeps every committed grade through a power cut. secure_delete writes zeros
		// over what is deleted, so an erased person is not left in the file's free space.
		if d.write, err = sql.Open("sqlite", dsn+"&_journal_mode=WAL&_synchronous=FULL&_txlock=immediate&_pragma=secure_delete(1)"); err != nil {
			return nil, err
		}
		if d.read, err = sql.Open("sqlite", dsn+"&_query_only=1"); err != nil {
			return nil, err
		}
	}
	d.write.SetMaxOpenConns(1)
	d.read.SetMaxOpenConns(readers)
	d.read.SetMaxIdleConns(readers)
	if err := d.write.PingContext(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// Close ends the connections.
func (d *DB) Close() { d.read.Close(); d.write.Close() }

// Postgres reports whether this is Postgres, not SQLite.
func (d *DB) Postgres() bool { return d.postgres }

// Name says to a person which database this is, without a user or password.
func (d *DB) Name() string { return d.name }

func (d *DB) hook(ctx context.Context, query string) error {
	if d.Hook == nil {
		return nil
	}
	return d.Hook(ctx, query)
}

// statement is query without the comments before it.
func statement(query string) string {
	query = strings.TrimSpace(query)
	for strings.HasPrefix(query, "--") {
		_, query, _ = strings.Cut(query, "\n")
		query = strings.TrimSpace(query)
	}
	return query
}

// isRead reports whether query only reads: a SELECT, or a WITH, which in Guildhall never changes data.
func isRead(query string) bool {
	words := strings.Fields(statement(query))
	return len(words) > 0 && (strings.EqualFold(words[0], "SELECT") || strings.EqualFold(words[0], "WITH"))
}

// wait returns once no write transaction runs.
func (d *DB) wait(ctx context.Context) error {
	if err := d.take(ctx); err != nil {
		return err
	}
	<-d.turn
	return nil
}

func (d *DB) take(ctx context.Context) error {
	select {
	case d.turn <- struct{}{}:
		return nil
	default:
	}
	_ = d.hook(ctx, "waits")
	defer d.hook(ctx, "waited")
	t := time.NewTimer(writeWait)
	defer t.Stop()
	select {
	case d.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return ErrBusy
	}
}

// on is the connections query runs on.
func (d *DB) on(ctx context.Context, query string) (*sql.DB, error) {
	if err := d.hook(ctx, query); err != nil {
		return nil, err
	}
	if isRead(query) {
		return d.read, nil
	} else if accessEnds.MatchString(statement(query)) {
		return nil, errors.New("a statement that can end access runs in a transaction only")
	}
	return d.write, d.wait(ctx)
}

// whole is ctx for a statement on on. One on the connection that writes runs to its end though the request is gone:
// pgx closes a connection whose statement is cut short, and the hold on the database would end with it (Serve).
func (d *DB) whole(ctx context.Context, on *sql.DB) context.Context {
	if on == d.write {
		return context.WithoutCancel(ctx)
	}
	return ctx
}

// quiet are writes that pages need no notification of, including a notebook the saving editor already holds.
// A test holds that no answer a page may follow reads them.
var quiet = regexp.MustCompile(`^(?:INSERT INTO|UPDATE|DELETE FROM) (?:jobs|audit_events|sign_in_places|course_notebooks)\b|^INSERT INTO sessions\b`)

// Quiet reports whether query is a write of which Changed tells nobody.
func Quiet(query string) bool { return quiet.MatchString(statement(query)) }

// Changed is closed at the next write that changed a row a page may show (Quiet). All of them go through this process
// (Serve), so it misses none.
func (d *DB) Changed() <-chan struct{} {
	d.news.Lock()
	defer d.news.Unlock()
	if d.news.next == nil {
		d.news.next = make(chan struct{})
	}
	return d.news.next
}

// Tell closes Changed for what a page shows and no table holds.
func (d *DB) Tell() { d.wrote() }

func (d *DB) wrote() {
	d.news.Lock()
	defer d.news.Unlock()
	if d.news.next != nil {
		close(d.news.next)
		d.news.next = nil
	}
}

// returns tells of a write that gives rows back, which is done once its caller has read them: only then is the one
// connection that writes free again.
func (d *DB) returns(on *sql.DB, query string) {
	if on == d.write && !Quiet(query) {
		go func() {
			if c, err := on.Conn(context.Background()); err == nil {
				c.Close()
			}
			d.wrote()
		}()
	}
}

// news reports whether a write changed a row a page may show. One whose end is not known may have.
func news(res sql.Result, err error, query string) bool {
	if Quiet(query) {
		return false
	} else if err != nil {
		return true
	}
	n, err := res.RowsAffected()
	return err != nil || n > 0
}

func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	on, err := d.on(ctx, query)
	if err != nil {
		return nil, err
	}
	res, err := on.ExecContext(d.whole(ctx, on), query, args...)
	if on == d.write && news(res, err, query) {
		d.wrote()
	}
	return res, err
}

func (d *DB) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	on, err := d.on(ctx, query)
	if err != nil {
		return nil, err
	}
	return on.PrepareContext(d.whole(ctx, on), query)
}

func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	on, err := d.on(ctx, query)
	if err != nil {
		return nil, err
	}
	defer d.returns(on, query)
	return on.QueryContext(d.whole(ctx, on), query, args...)
}

func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	on, err := d.on(ctx, query)
	if err != nil {
		return failed(ctx, d.read, err)
	}
	defer d.returns(on, query)
	return on.QueryRowContext(d.whole(ctx, on), query, args...)
}

// failed is a row whose Scan fails with err. database/sql makes one only from its driver's error.
func failed(ctx context.Context, d *sql.DB, err error) *sql.Row {
	return d.QueryRowContext(ctx, "SELECT $1", failure{err})
}

type failure struct{ err error }

func (f failure) Value() (driver.Value, error) { return nil, f.err }

// Tx is the write transaction (DB.Tx), or a snapshot to read (DB.Snapshot).
type Tx struct {
	*sql.Tx
	d     *DB
	on    *sql.DB
	after []func()
	ended bool // someone may have lost access (accessEnds)
	news  bool // it changed what a page may show
}

// see is called with each statement before it runs, and returns the context it runs with.
func (t *Tx) see(ctx context.Context, query string) (context.Context, error) {
	t.ended = t.ended || accessEnds.MatchString(statement(query))
	return t.d.whole(ctx, t.on), cmp.Or(t.d.hook(ctx, query), ctx.Err())
}

func (t *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	ctx, err := t.see(ctx, query)
	if err != nil {
		return nil, err
	}
	res, err := t.Tx.ExecContext(ctx, query, args...)
	t.news = t.news || news(res, err, query)
	return res, err
}

func (t *Tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	ctx, err := t.see(ctx, query)
	if err != nil {
		return nil, err
	}
	t.news = t.news || !isRead(query) && !Quiet(query)
	return t.Tx.QueryContext(ctx, query, args...)
}

func (t *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	ctx, err := t.see(ctx, query)
	if err != nil {
		return failed(ctx, t.d.read, err)
	}
	t.news = t.news || !isRead(query) && !Quiet(query)
	return t.Tx.QueryRowContext(ctx, query, args...)
}

// Tx runs f in the write transaction, one at a time, and commits what it did unless it fails. When f may have taken
// access away, what that access had opened ends in the same commit (endLostDeliveries).
func (d *DB) Tx(ctx context.Context, f func(*Tx) error) error {
	if err := d.hook(ctx, "turn"); err != nil {
		return err
	}
	if err := d.take(ctx); err != nil {
		return err
	}
	began := clock.Now()
	d.began.Store(&began)
	defer func() {
		d.began.Store(nil)
		<-d.turn
	}()
	return d.tx(ctx, d.write, nil, func(tx *Tx) error {
		if d.postgres {
			// Another process, such as setup-token, takes its turn too.
			if _, err := tx.Tx.ExecContext(d.whole(ctx, d.write), "SET LOCAL lock_timeout = '10s'; SELECT pg_advisory_xact_lock(7483)"); err != nil {
				if IsBusy(err) {
					return ErrBusy
				}
				return err
			}
		}
		if err := f(tx); err != nil || !tx.ended {
			return err
		}
		return New(tx).endLostDeliveries(ctx)
	})
}

// Settled returns once no write transaction runs, also one whose connection to Postgres broke while it was committed.
func (d *DB) Settled(ctx context.Context) error {
	if !d.postgres {
		return d.wait(ctx)
	}
	_, err := d.ExecContext(ctx, "SELECT pg_advisory_xact_lock(7483)")
	return err
}

// Through is a moment up to which everything stamped with clock.Now in a write transaction is committed: the last one
// before the write under way, or before now.
func (d *DB) Through() time.Time {
	t := clock.Now()
	if began := d.began.Load(); began != nil && began.Before(t) {
		t = *began
	}
	return t.Add(-time.Millisecond)
}

// Write is Tx for work that needs its queries only.
func (d *DB) Write(ctx context.Context, f func(*Queries) error) error {
	return d.Tx(ctx, func(tx *Tx) error { return f(New(tx)) })
}

// Atomic runs f in the write transaction q is in, or in one of its own.
func (q *Queries) Atomic(ctx context.Context, f func(*Queries) error) error {
	if d, ok := q.db.(*DB); ok {
		return d.Write(ctx, f)
	}
	return f(q)
}

// Snapshot runs f on the database as it is now, whatever is written meanwhile. f only reads.
func (d *DB) Snapshot(ctx context.Context, f func(*Tx) error) error {
	var opts *sql.TxOptions
	if d.postgres {
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	}
	return d.tx(ctx, d.read, opts, f)
}

func (d *DB) tx(ctx context.Context, on *sql.DB, opts *sql.TxOptions, f func(*Tx) error) error {
	raw, err := on.BeginTx(d.whole(ctx, on), opts)
	if err != nil {
		return err
	}
	defer raw.Rollback()
	say := d.hook
	if on == d.read {
		say = func(context.Context, string) error { return nil }
	}
	if err := say(ctx, "begin"); err != nil {
		return err
	}
	tx := &Tx{Tx: raw, d: d, on: on}
	if err := f(tx); err != nil {
		_ = say(ctx, "rollback")
		return err
	}
	if err := cmp.Or(say(ctx, "commit"), ctx.Err()); err != nil {
		return err
	}
	if err := cmp.Or(raw.Commit(), say(ctx, "committed")); err != nil {
		return err
	}
	if on == d.write && tx.news {
		d.wrote()
	}
	for _, f := range tx.after {
		f()
	}
	return nil
}

// After runs f once the transaction q is in has committed, or now when q is in none.
func (q *Queries) After(f func()) {
	if t, ok := q.db.(*Tx); ok {
		t.after = append(t.after, f)
		return
	}
	f()
}

// IsBusy reports whether err is a write given up after a wait: ErrBusy, or one Postgres ended at its time limit (Serve).
// Nothing of it was kept.
func IsBusy(err error) bool {
	e := (*pgconn.PgError)(nil)
	return errors.Is(err, ErrBusy) || errors.As(err, &e) && (e.Code == "55P03" || e.Code == "57014")
}

// NoRow is err, or none when the query found no row.
func NoRow(err, none error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return none
	}
	return err
}

// IsUnique reports whether err is a write refused because a unique value is there already.
func IsUnique(err error) bool {
	if e := (*pgconn.PgError)(nil); errors.As(err, &e) {
		return e.Code == "23505"
	}
	e := (*sqlite.Error)(nil)
	return errors.As(err, &e) && (e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || e.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}
