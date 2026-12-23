// Package backup moves an installation: guildhall backup writes one file with the database, Guildhall's own files (the key
// file among them), and guildhall restore puts it into an empty installation.
//
// The file is a gzipped tar: manifest.json, data/..., db/<table>/<part> with a row to a line as a JSON list,
// db/last-ids.json, and last of all end, so a file cut short is known. It is the same for SQLite and Postgres, so it also
// moves an installation from one to the other.
package backup

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

const (
	format = 2
	part   = 4 << 20 // of a table's rows, as a tar entry needs its size first
)

type manifest struct {
	Format int       `json:"format"`
	Schema int       `json:"schema"`
	Made   time.Time `json:"made"`
	Tables []table   `json:"tables"`
}

type table struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
}

// value is one value of a row in the file: a time as {"t": microseconds}, bytes as {"b": base64}, all else as itself.
type value struct {
	T *int64  `json:"t,omitempty"`
	B *[]byte `json:"b,omitempty"`
}

// encode is v, of a column of the declared type kind, as a line holds it. SQLite keeps a time and a boolean as numbers.
func encode(v any, kind string) any {
	switch x := v.(type) {
	case time.Time:
		t := x.UnixMicro()
		return value{T: &t}
	case []byte:
		return value{B: &x}
	case int64:
		if kind == "TIMESTAMPTZ" {
			return value{T: &x}
		} else if kind == "BOOLEAN" {
			return x != 0
		}
	}
	return v
}

func decode(raw json.RawMessage) (any, error) {
	if raw[0] == '{' {
		var v value
		err := json.Unmarshal(raw, &v)
		if v.T != nil {
			return time.UnixMicro(*v.T).UTC(), err
		} else if v.B != nil {
			return *v.B, err
		}
		return nil, cmp.Or(err, errors.New("a value of no known kind"))
	}
	if n, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
		return n, nil
	}
	var v any
	err := json.Unmarshal(raw, &v)
	return v, err
}

const usage = `usage:
  guildhall backup > guildhall-backup.tar.gz     while Guildhall runs
  guildhall restore < guildhall-backup.tar.gz    into an empty installation, before its first start
In a container the program is /guildhall. The install page for Docker or Kubernetes has the whole command.`

// Main is guildhall backup, which writes the file to stdout, and guildhall restore, which reads it from stdin.
func Main(ctx context.Context, args []string, dir string, dbURL string, stdin io.Reader, stdout, stderr io.Writer) int {
	f, _ := stdout.(*os.File)
	if len(args) != 1 || args[0] == "backup" && terminal(f) {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	pool, err := db.Open(ctx, dbURL, dir)
	if err == nil {
		defer pool.Close()
		var said string
		if args[0] == "backup" {
			said, err = Write(ctx, pool, dir, stdout)
		} else {
			said, err = Restore(ctx, pool, dir, stdin)
		}
		if err == nil {
			fmt.Fprintln(stderr, said)
			return 0
		}
	}
	fmt.Fprintf(stderr, "guildhall %s: %v\n", args[0], err)
	return 1
}

func terminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Write writes a backup to w. Guildhall may run meanwhile: the database is read as it was at one moment. It returns what
// to tell the operator.
func Write(ctx context.Context, pool *db.DB, dir string, w io.Writer) (string, error) {
	m := manifest{Format: format, Made: time.Now().UTC().Truncate(time.Second)}
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	var skipped []string
	var people int64
	err := pool.Snapshot(ctx, func(tx *db.Tx) (err error) {
		if m.Schema, _, err = pool.SchemaVersion(ctx); err != nil {
			return err
		}
		if m.Schema == 0 {
			return errors.New("there is nothing to back up: Guildhall has never run on this database")
		}
		if m.Tables, err = tables(ctx, pool, tx); err != nil {
			return err
		}
		if people, err = db.New(tx).CountPeople(ctx); err != nil {
			return err
		}
		if err := putJSON(tw, "manifest.json", m); err != nil {
			return err
		}
		if skipped, err = putFiles(tw, "data", dir, leftOut); err != nil {
			return err
		}
		for _, t := range m.Tables {
			if err := putRows(ctx, tx, tw, t); err != nil {
				return fmt.Errorf("table %s: %w", t.Name, err)
			}
		}
		last, err := pool.LastIDs(ctx, tx)
		if err != nil {
			return err
		}
		return putJSON(tw, "db/last-ids.json", last)
	})
	if err != nil {
		return "", err
	}
	if err := put(tw, "end", 0o600, nil); err != nil {
		return "", err
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		return "", err
	}
	// Named, as a command with other settings than the server's would back up another database.
	said := fmt.Sprintf("Backup complete: %s, accounts: %d. ", pool.Name(), people) + "It holds the key file, the Ludus API key, the credentials of linked repositories, every login and all answers: keep it private."
	if os.Getenv("GUILDHALL_SECRET_KEY") != "" {
		said += " GUILDHALL_SECRET_KEY is not in it: keep that too, or the Ludus API key and the credentials of linked repositories have to be entered again."
	}
	if len(skipped) > 0 {
		said += "\nLeft out, as they are links or no plain files: " + strings.Join(skipped, ", ")
	}
	return said, nil
}

// leftOut is the files of the data directory no backup holds: the setup token, those half written, and the database,
// whose rows it holds.
func leftOut(name string) bool {
	return strings.HasPrefix(name, identity.SetupFileName) || strings.HasPrefix(name, ".") || db.IsFile(name)
}

// tables are every table with its columns, but the schema's version, which the manifest holds.
func tables(ctx context.Context, pool *db.DB, tx *db.Tx) ([]table, error) {
	names, err := pool.Tables(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []table
	for _, n := range names {
		if n == "schema_version" {
			continue
		}
		rows, err := tx.QueryContext(ctx, "SELECT * FROM "+n+" WHERE false")
		if err != nil {
			return nil, err
		}
		cols, err := rows.Columns()
		if err := errors.Join(err, rows.Close()); err != nil {
			return nil, err
		}
		out = append(out, table{n, cols})
	}
	return out, nil
}

func putRows(ctx context.Context, tx *db.Tx, tw *tar.Writer, t table) error {
	rows, err := tx.QueryContext(ctx, "SELECT "+strings.Join(t.Columns, ", ")+" FROM "+t.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	row, at := make([]any, len(types)), make([]any, len(types))
	for i := range row {
		at[i] = &row[i]
	}
	c := &parts{tw: tw, prefix: "db/" + t.Name + "/"}
	lines := json.NewEncoder(c)
	lines.SetEscapeHTML(false)
	for rows.Next() {
		if err := rows.Scan(at...); err != nil {
			return err
		}
		for i, v := range row {
			row[i] = encode(v, types[i].DatabaseTypeName())
		}
		if err := lines.Encode(row); err != nil {
			return err
		}
	}
	return cmp.Or(rows.Err(), c.flush())
}

// parts writes a table's rows as tar entries of at most about part bytes.
type parts struct {
	tw     *tar.Writer
	prefix string
	n      int
	buf    []byte
}

func (c *parts) Write(b []byte) (int, error) {
	c.buf = append(c.buf, b...)
	if len(c.buf) >= part {
		return len(b), c.flush()
	}
	return len(b), nil
}

func (c *parts) flush() error {
	if len(c.buf) == 0 {
		return nil
	}
	err := put(c.tw, fmt.Sprintf("%s%06d", c.prefix, c.n), 0o600, c.buf)
	c.n, c.buf = c.n+1, c.buf[:0]
	return err
}

func put(tw *tar.Writer, name string, mode fs.FileMode, b []byte) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: int64(mode.Perm()), Size: int64(len(b)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err := tw.Write(b)
	return err
}

func putJSON(tw *tar.Writer, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return put(tw, name, 0o600, b)
}

// putFiles keeps the plain files under dir, and returns the others.
func putFiles(tw *tar.Writer, prefix, dir string, skip func(name string) bool) (others []string, err error) {
	err = filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(dir, at)
		if err != nil || skip(name) {
			return err
		}
		entry := path.Join(prefix, filepath.ToSlash(name))
		if !d.Type().IsRegular() {
			others = append(others, entry)
			return nil
		}
		f, err := os.Open(at)
		if err != nil {
			return err
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: entry, Mode: int64(fi.Mode().Perm()), Size: fi.Size(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := io.CopyN(tw, f, fi.Size()); err != nil {
			return fmt.Errorf("%s changed while it was read; run the backup again: %w", entry, err)
		}
		return nil
	})
	return others, err
}
