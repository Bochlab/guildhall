// Package lrs is what of the record store reaches outside Guildhall: the readers an Admin allows, and the optional copy of
// every statement to another record store. The rules of xAPI are in package cmi5.
package lrs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// Base is the path of the endpoint outside systems read from, below GUILDHALL_URL.
const Base = "/xapi/"

var (
	// ErrNoReader is a reader that is not there: never made, or removed.
	ErrNoReader = errors.New("no such reader")
	// ErrBadReader is a reader asked for with a name or Course Guildhall does not take.
	ErrBadReader = errors.New("a reader needs a name of at most 100 characters, and a Course that exists or none")
)

// LRS is the readers and the copy of one database.
type LRS struct {
	pool *db.DB
	copy copier
}

// Statements is the statements of a reach: a Course's, a registration's, or all of them.
type Statements struct {
	Pool         *db.DB
	Slug         string
	Registration int64
}

func text(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func at(t time.Time) db.Time { return db.Time{Time: t, Valid: !t.IsZero()} }

func (s Statements) Find(ctx context.Context, q cmi5.Query) ([][]byte, error) {
	dq, id := db.Or(ctx, s.Pool), sql.NullInt64{Int64: s.Registration, Valid: s.Registration != 0}
	p := db.FindStatementsParams{ReachID: id, ReachSlug: text(s.Slug), ID: q.ID, Voided: q.Voided, Agent: q.Agent, Activity: q.Activity,
		Verb: q.Verb, Registration: q.Registration, RelatedAgents: q.RelatedAgents, RelatedActivities: q.RelatedActivities, Defined: q.Defined,
		Since: at(q.Since), Until: at(q.Until), Ascending: q.Ascending, Lim: int32(q.Limit),
		Filtered: q.Agent != "" || q.Activity != "" || q.Verb != "" || q.Registration != ""}
	if q.After != "" {
		a, err := dq.StatementPlace(ctx, db.StatementPlaceParams{ID: q.After, ReachID: id, ReachSlug: text(s.Slug)})
		if err != nil {
			return nil, db.NoRow(err, cmi5.ErrCursor)
		}
		p.AfterAt, p.AfterSeq = a.StoredAt, sql.NullInt64{Int64: a.Seq, Valid: true}
	}
	rows, err := dq.FindStatements(ctx, p)
	out := make([][]byte, len(rows))
	for i, b := range rows {
		out[i] = []byte(b)
	}
	return out, err
}

// Through is DB.Through: a statement is stamped and committed in one write transaction.
func (s Statements) Through() time.Time { return s.Pool.Through() }

func (s Statements) Files(ctx context.Context, ids []string) ([]cmi5.File, error) {
	q, seen, out := db.Or(ctx, s.Pool), map[string]bool{}, []cmi5.File{}
	for _, id := range ids {
		rows, err := q.Attachments(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, f := range rows {
			if !seen[f.Sha2] {
				seen[f.Sha2] = true
				out = append(out, cmi5.File{SHA2: f.Sha2, Type: f.ContentType, Content: f.Content})
			}
		}
	}
	return out, nil
}

func hash(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// AddReader makes a credential that reads the statements of the Course slug, or of all when slug is empty. Its secret
// is in the answer alone.
func (l *LRS) AddReader(ctx context.Context, name, slug string) (api.LRSReader, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return api.LRSReader{}, ErrBadReader
	}
	q := db.New(l.pool)
	if slug != "" {
		if known, err := q.CourseSlugKnown(ctx, slug); err != nil {
			return api.LRSReader{}, err
		} else if !known {
			return api.LRSReader{}, ErrBadReader
		}
	}
	r := api.LRSReader{Name: name, Course: slug, Key: rand.Text(), Secret: rand.Text() + rand.Text()}
	var err error
	r.ID, err = q.AddReader(ctx, db.AddReaderParams{Name: name, Slug: text(slug), Key: r.Key, SecretHash: hash(r.Secret)})
	return r, err
}

// Readers is every reader, without its secret.
func (l *LRS) Readers(ctx context.Context) ([]api.LRSReader, error) {
	rows, err := db.New(l.pool).ListReaders(ctx)
	out := make([]api.LRSReader, len(rows))
	for i, r := range rows {
		out[i] = api.LRSReader{ID: r.ID, Name: r.Name, Course: r.Slug.String, Key: r.Key}
		if r.UsedAt.Valid {
			out[i].Used = &r.UsedAt.Time
		}
	}
	return out, err
}

// RemoveReader ends reader id at once: every request looks it up.
func (l *LRS) RemoveReader(ctx context.Context, id int64) (name string, err error) {
	name, err = db.New(l.pool).DeleteReader(ctx, id)
	err = db.NoRow(err, ErrNoReader)
	return name, err
}

// Access is what the reader of an Authorization header reaches: statements, and what they say of agents and
// activities, never a document. ErrNoReader when it is none's.
func (l *LRS) Access(ctx context.Context, authorization string) (cmi5.Access, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(authorization, "Basic "))
	key, secret, ok := strings.Cut(string(b), ":")
	if err != nil || !ok || strings.Contains(key, "\x00") {
		return cmi5.Access{}, ErrNoReader
	}
	r, err := db.New(l.pool).ReaderOf(ctx, db.ReaderOfParams{Key: strings.ToValidUTF8(key, ""), SecretHash: hash(secret)})
	if err != nil {
		return cmi5.Access{}, db.NoRow(err, ErrNoReader)
	}
	if time.Since(r.UsedAt.Time) > time.Minute {
		ctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond) // a read does not wait for a write to end
		defer cancel()
		db.New(l.pool).UseReader(ctx, db.UseReaderParams{ID: r.ID, Now: db.At(time.Now())})
	}
	return cmi5.Access{Read: Statements{Pool: l.pool, Slug: r.Slug.String}, Base: Base}, nil
}
