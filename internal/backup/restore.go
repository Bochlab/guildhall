package backup

import (
	"archive/tar"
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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// Restore puts the backup r holds into an empty installation, all of it or nothing. The files are written beside their
// places first, the rows loaded, and the files moved last, before the commit; when that fails they move back. When only the
// answer to the commit is lost, the files go with the rows as they are found then.
func Restore(ctx context.Context, pool *db.DB, dir string, r io.Reader) (string, error) {
	release, err := pool.Serve(ctx, nil, func(error) {})
	if errors.Is(err, db.ErrInUse) {
		return "", errors.New("something still uses this database: stop Guildhall first. Nothing was changed")
	} else if err != nil {
		return "", err
	}
	defer release()
	if err := empty(ctx, pool); err != nil {
		return "", err
	}
	// Kept in the data directory while it is read twice: the first time only checks it.
	spool, err := os.CreateTemp(dir, ".restore-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(spool.Name())
	defer spool.Close()
	if _, err := io.Copy(spool, r); err != nil {
		return "", err
	}
	m, err := verify(ctx, pool, spool)
	if err != nil {
		return "", err
	}
	a, err := open(spool)
	if err != nil {
		return "", err
	}
	moves := moves{}
	done := false
	defer func() { moves.clean(done) }()
	for ; a.err == nil && !strings.HasPrefix(a.name, "db/"); a.next() {
		if at, ok := place(dir, a.name); ok {
			if err := moves.stage(a, at, dir); err != nil {
				return "", fmt.Errorf("%w. Nothing was changed", err)
			}
		}
	}
	if a.err != nil {
		return "", a.err
	}
	if err := pool.Refill(ctx, m.Schema, func(tx *db.Tx) error { return load(ctx, pool, tx, m, a) }, moves.run); err != nil {
		var look error
		if moves.ran {
			done, look = committed(ctx, pool)
		}
		if look != nil {
			return "", fmt.Errorf("%w. It is not known whether the backup was restored, as the database does not answer (%w). The backup's files are in place%s. "+
				"Once the database answers, run this restore again: if it says that this installation has accounts, this one was complete", err, look, moves.kept())
		} else if !done {
			if back := moves.undo(); back != nil {
				return "", fmt.Errorf("%w. The database is as it was, but not every file (%w)%s", err, back, moves.kept())
			}
			return "", fmt.Errorf("%w. Nothing was changed", err)
		}
	}
	done = true
	return fmt.Sprintf("Restored the backup of %s into %s. Start Guildhall now. Everyone signs in again. The installation it was made on must stay stopped: "+
		"both would use one Ludus key and one WireGuard identity, and act on the same Ranges.", m.Made.Format("2006-01-02 15:04 UTC"), pool.Name()), nil
}

// committed reports whether the restore's rows are there, once its transaction is over: it may outlive its connection. It
// asks again for two minutes, as long as a Postgres takes to start again, or until ctx ends.
func committed(ctx context.Context, pool *db.DB) (yes bool, err error) {
	within, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	for {
		if err = pool.Settled(within); err == nil {
			if yes, err = accounts(within, pool); err == nil {
				return yes, nil
			}
		}
		select {
		case <-ctx.Done():
			return false, err
		case <-within.Done():
			return false, err
		case <-time.After(time.Second):
		}
	}
}

// empty refuses a database that has accounts, or tables that are not Guildhall's.
func empty(ctx context.Context, pool *db.DB) error {
	if there, err := accounts(ctx, pool); err != nil {
		return fmt.Errorf("%w. Nothing was changed", err)
	} else if there {
		return errors.New("this installation has accounts, and a restore never writes over one: restore into a new, empty one. Nothing was changed")
	}
	return nil
}

func accounts(ctx context.Context, pool *db.DB) (bool, error) {
	current, known, err := pool.SchemaVersion(ctx)
	if err != nil || current == 0 {
		return false, err
	} else if current > known {
		return false, db.ErrNewerSchema
	}
	n, err := db.New(pool).CountPeople(ctx)
	return n > 0, err
}

// place is where an entry goes on disk; false for one that is no file of ours.
func place(dir, entry string) (string, bool) {
	kind, name, ok := strings.Cut(entry, "/")
	if !ok || kind != "data" {
		return "", false
	}
	return filepath.Join(dir, filepath.FromSlash(name)), true
}

// verify reads the whole backup and changes nothing.
func verify(ctx context.Context, pool *db.DB, f *os.File) (m manifest, err error) {
	bad := func(why string) (manifest, error) {
		return m, errors.New(why + ". Nothing was changed")
	}
	a, err := open(f)
	if err != nil {
		return bad("this is not a backup of Guildhall (" + err.Error() + ")")
	}
	if a.name != "manifest.json" || json.NewDecoder(a.tr).Decode(&m) != nil || m.Format == 0 {
		return bad("this is not a backup of Guildhall")
	}
	if m.Format != format {
		return bad(fmt.Sprintf("this backup is of format %d, and this Guildhall restores format %d: restore it with the release that made it", m.Format, format))
	}
	if _, known, err := pool.SchemaVersion(ctx); err != nil {
		return m, err
	} else if m.Schema > known {
		return bad(fmt.Sprintf("this backup is of a newer Guildhall (schema %d; this release knows up to %d): restore it with that release", m.Schema, known))
	}
	last := ""
	for a.next(); a.err == nil; a.next() {
		last = a.name
		kind, name, _ := strings.Cut(last, "/")
		if last != path.Clean(last) || !filepath.IsLocal(filepath.FromSlash(last)) || kind == "data" && leftOut(name) ||
			!slices.Contains([]string{"data", "db", "end"}, kind) {
			return bad("the backup holds the name " + last)
		}
	}
	if !errors.Is(a.err, io.EOF) {
		return bad("the backup is damaged (" + a.err.Error() + ")")
	}
	if last != "end" {
		return bad("the backup is not complete")
	}
	return m, nil
}

// archive reads a backup's entries in order: name is the one tr stands at, err why there is none.
type archive struct {
	tr   *tar.Reader
	name string
	mode os.FileMode
	err  error
}

func open(f *os.File) (*archive, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	a := &archive{tr: tar.NewReader(gz)}
	a.next()
	return a, nil
}

func (a *archive) next() {
	h, err := a.tr.Next()
	if a.err = err; err == nil {
		a.name, a.mode = h.Name, os.FileMode(h.Mode).Perm()
	}
}

// moves are the files of a backup on their way to their places.
type moves struct {
	dirs map[string]string // where those of each root wait, on its own file system
	all  []move
	made []string // directories, in the order they were made
	ran  bool     // every file is in its place
}

type move struct {
	from, at string
	was      bool // one was there, and waits at from.was
	done     bool
}

// stage writes the entry's file where it waits for run.
func (m *moves) stage(a *archive, at, root string) error {
	dir, ok := m.dirs[root]
	if !ok {
		var err error
		if dir, err = os.MkdirTemp(root, ".restore-*"); err != nil {
			return err
		}
		if m.dirs == nil {
			m.dirs = map[string]string{}
		}
		m.dirs[root] = dir
	}
	from := filepath.Join(dir, strconv.Itoa(len(m.all)))
	f, err := os.OpenFile(from, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	m.all = append(m.all, move{from: from, at: at})
	_, err = io.Copy(f, a.tr)
	return errors.Join(err, f.Chmod(a.mode), f.Sync(), f.Close())
}

// run moves each file to its place, over one that is there.
func (m *moves) run() error {
	for i := range m.all {
		f := &m.all[i]
		if err := m.mkdir(filepath.Dir(f.at)); err != nil {
			return err
		}
		switch err := os.Rename(f.at, f.from+".was"); {
		case err == nil:
			f.was = true
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
		if err := os.Rename(f.from, f.at); err != nil {
			return err
		}
		f.done = true
	}
	m.ran = true
	return nil
}

func (m *moves) mkdir(dir string) error {
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		return nil
	}
	if err := m.mkdir(filepath.Dir(dir)); err != nil {
		return err
	}
	err := os.Mkdir(dir, 0o755)
	if err == nil {
		m.made = append(m.made, dir)
	}
	return err
}

// undo puts everything back as it was before run. What it cannot put back stays where it waits.
func (m *moves) undo() (err error) {
	for i := len(m.all) - 1; i >= 0; i-- {
		f := &m.all[i]
		if f.was {
			back := os.Rename(f.from+".was", f.at)
			f.was = back != nil
			err = errors.Join(err, back)
		} else if f.done {
			err = errors.Join(err, os.Remove(f.at))
		}
	}
	for _, dir := range slices.Backward(m.made) {
		err = errors.Join(err, os.Remove(dir))
	}
	return err
}

// kept says where each file is that was here before and is not back in its place.
func (m *moves) kept() string {
	var out []string
	for _, f := range m.all {
		if f.was {
			out = append(out, f.at+" is "+f.from+".was")
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "; what they replaced is kept: " + strings.Join(out, ", ")
}

// clean removes the directories the files waited in, but unless the restore is done no file that was here before.
func (m *moves) clean(done bool) {
	for _, f := range m.all {
		if done || !f.was {
			os.Remove(f.from)
			os.Remove(f.from + ".was")
		}
	}
	for _, dir := range m.dirs {
		os.Remove(dir) // not one that still holds something
	}
}

// rows reads one table's parts as one stream.
type rows struct {
	a      *archive
	prefix string
}

func (r rows) Read(b []byte) (int, error) {
	for r.a.err == nil && strings.HasPrefix(r.a.name, r.prefix) {
		n, err := r.a.tr.Read(b)
		if errors.Is(err, io.EOF) {
			r.a.next()
			err = nil
		}
		if n > 0 || err != nil {
			return n, err
		}
	}
	if r.a.err != nil {
		return 0, r.a.err
	}
	return 0, io.EOF
}

// load fills the tables of the backup's own schema, which must be exactly those the backup holds.
func load(ctx context.Context, pool *db.DB, tx *db.Tx, m manifest, a *archive) error {
	own, err := tables(ctx, pool, tx)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(own, m.Tables) {
		return fmt.Errorf("the backup does not hold the tables of its schema %d", m.Schema)
	}
	for _, t := range m.Tables {
		if err := loadRows(ctx, tx, t, rows{a, "db/" + t.Name + "/"}); err != nil {
			return fmt.Errorf("table %s: %w", t.Name, err)
		}
	}
	if a.err != nil || a.name != "db/last-ids.json" {
		return fmt.Errorf("the backup holds %s, which its manifest does not name", a.name)
	}
	last := map[string]int64{}
	if err := json.NewDecoder(a.tr).Decode(&last); err != nil {
		return err
	}
	for name, n := range last {
		if err := pool.SetLastID(ctx, tx, name, n); err != nil {
			return err
		}
	}
	// A login may have ended after the backup, by a logout, a disable or an Admin. So all end, and with them every
	// publisher launch, whose link and lease hold only while its login does. So may an API key.
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM api_keys")
	return err
}

func loadRows(ctx context.Context, tx *db.Tx, t table, r io.Reader) error {
	marks := make([]string, len(t.Columns))
	for i := range marks {
		marks[i] = fmt.Sprintf("$%d", i+1)
	}
	add, err := tx.PrepareContext(ctx, "INSERT INTO "+t.Name+" ("+strings.Join(t.Columns, ", ")+") VALUES ("+strings.Join(marks, ", ")+")")
	if err != nil {
		return err
	}
	defer add.Close()
	for lines := json.NewDecoder(r); ; {
		var line []json.RawMessage
		if err := lines.Decode(&line); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		row := make([]any, len(line))
		for i := range line {
			if row[i], err = decode(line[i]); err != nil {
				return err
			}
		}
		if _, err := add.ExecContext(ctx, row...); err != nil {
			return err
		}
	}
}
