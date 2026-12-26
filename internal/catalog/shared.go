package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// unused is how long what an lru keeps stays once nobody asks for any of it.
const unused = 10 * time.Minute

// lru keeps what was read last, up to most bytes and always the newest, so that a whole class shares one copy.
type lru[K comparable, V any] struct {
	most    int
	mu      sync.Mutex
	held    []kept[K, V]        // the last used last
	idle    *time.Timer         // lets go of all of it
	loading map[K]chan struct{} // those being read now, each closed once it is here
}

type kept[K comparable, V any] struct {
	key  K
	size int
	v    V
}

func (l *lru[K, V]) get(k K) (v V, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i := slices.IndexFunc(l.held, func(e kept[K, V]) bool { return e.key == k })
	if i < 0 {
		return v, false
	}
	l.idle.Reset(unused)
	e := l.held[i]
	l.held = append(slices.Delete(l.held, i, i+1), e)
	return e.v, true
}

func (l *lru[K, V]) put(k K, v V, size int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.idle == nil {
		l.idle = time.AfterFunc(unused, l.clear)
	}
	l.idle.Reset(unused)
	l.held = append(slices.DeleteFunc(l.held, func(e kept[K, V]) bool { return e.key == k }), kept[K, V]{k, size, v})
	total := 0
	for i := len(l.held) - 1; i >= 0; i-- {
		if total += l.held[i].size; total > l.most && i < len(l.held)-1 {
			l.held = slices.Delete(l.held, 0, i+1)
			return
		}
	}
}

func (l *lru[K, V]) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.held = nil
}

// load is get, or what read answers with its size: whoever asks for the same meanwhile waits for it. Who calls it holds a
// connection already (a transaction), which read uses. Otherwise all connections could be with those who wait for the one
// that needs one.
func (l *lru[K, V]) load(ctx context.Context, k K, read func() (V, int, error)) (v V, err error) {
	for {
		if v, ok := l.get(k); ok {
			return v, nil
		}
		l.mu.Lock()
		other, busy := l.loading[k]
		if !busy {
			if l.loading == nil {
				l.loading = map[K]chan struct{}{}
			}
			l.loading[k] = make(chan struct{})
			l.mu.Unlock()
			break
		}
		l.mu.Unlock()
		select {
		case <-other: // when it failed, the next one tries
		case <-ctx.Done():
			return v, ctx.Err()
		}
	}
	defer func() {
		l.mu.Lock()
		close(l.loading[k])
		delete(l.loading, k)
		l.mu.Unlock()
	}()
	if v, ok := l.get(k); ok { // it came between the look and the claim
		return v, nil
	}
	v, size, err := read()
	if err == nil {
		l.put(k, v, size)
	}
	return v, err
}

// keptFiles is how much of the files of Courses stays in memory. One is up to maxCourseFile, and a class that opens a
// lesson asks for it all at once, a video in many pieces. Without the shared copy 30 people on a video of 28 MB took
// more than 1 GiB.
const keptFiles = 64 << 20

type fileOf struct {
	version int64
	path    string
}

type sharedFile struct {
	sum string // SHA-256
	b   []byte
}

// shared is one file of a Course version, whose files never change, for all who ask at once. Do not change its bytes.
func (c *Catalog) shared(ctx context.Context, version int64, path string) (sharedFile, error) {
	k := fileOf{version, path}
	if f, ok := c.files.get(k); ok {
		return f, nil
	}
	var f sharedFile
	err := c.reading(ctx, func(q *db.Queries) (err error) {
		f, err = c.files.load(ctx, k, func() (sharedFile, int, error) {
			b, err := courseFile(ctx, q, version, path)
			return sharedFile{digestOf(b), b}, len(b), err
		})
		return err
	})
	return f, err
}

// reading runs f with one connection: the transaction that ctx carries (db.InTx), or one of its own.
func (c *Catalog) reading(ctx context.Context, f func(q *db.Queries) error) error {
	if tx := db.TxOf(ctx); tx != nil {
		return f(db.New(tx))
	}
	return c.pool.Snapshot(ctx, func(tx *db.Tx) error { return f(db.New(tx)) })
}

// keptPackages is how much of the ZIPs read last stays in memory: for the files a publisher's page asks for, and for a
// class that starts a unit at once.
const keptPackages = 64 << 20

type sharedZip struct {
	b  []byte
	zr *zip.Reader
}

// packageZip is the package of a Course version, which never changes, for all who ask at once. Do not change its bytes.
func (c *Catalog) packageZip(ctx context.Context, version int64) (sharedZip, error) {
	if z, ok := c.packages.get(version); ok {
		return z, nil
	}
	var z sharedZip
	err := c.reading(ctx, func(q *db.Queries) (err error) {
		z, err = c.packages.load(ctx, version, func() (sharedZip, int, error) {
			b, err := q.GetCoursePackageZip(ctx, version)
			if err != nil {
				return sharedZip{}, 0, err
			}
			zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			return sharedZip{b, zr}, len(b), err
		})
		return err
	})
	return z, err
}

// packageBytes is packageZip's ZIP for who reads with q: a transaction that ctx does not carry reads it itself.
func (c *Catalog) packageBytes(ctx context.Context, q *db.Queries, version int64) ([]byte, error) {
	if z, ok := c.packages.get(version); ok {
		return z.b, nil
	}
	if db.TxOf(ctx) == nil {
		return q.GetCoursePackageZip(ctx, version)
	}
	z, err := c.packageZip(ctx, version)
	return z.b, err
}

// CourseFile returns one file of a Course version as stored at Submit, for many readers at once: do not change its bytes.
func (c *Catalog) CourseFile(ctx context.Context, version int64, path string) ([]byte, error) {
	f, err := c.shared(ctx, version, path)
	return f.b, err
}

func courseFile(ctx context.Context, q *db.Queries, version int64, path string) ([]byte, error) {
	b, err := q.GetCourseFile(ctx, db.GetCourseFileParams{CourseID: version, Path: path})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoCourseFile
	}
	return b, err
}
