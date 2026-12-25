package catalog

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/source"
)

// A source is a linked Git repository. Its projects change only by pulling it, whoever pulls being the one who brought
// the change in. Its credential is sealed with Guildhall's secret key for its URL alone, and never shown again.

var ErrNoSource = errors.New("no such linked repository")

func toSource(s db.Source) api.Source {
	out := api.Source{ID: s.ID, URL: s.Url, Ref: s.Ref, Private: s.Private, HasCredential: len(s.Credential) > 0, HostKey: s.HostKey, Commit: s.CommitID,
		CommitAuthor: s.CommitAuthor, CommitMessage: s.CommitMessage, Problem: s.Problem, LinkedBy: s.CreatedBy}
	if s.PulledAt.Valid {
		out.PulledAt = &s.PulledAt.Time
	}
	return out
}

// Sources lists the linked repositories.
func (c *Catalog) Sources(ctx context.Context) ([]api.Source, error) {
	rows, err := db.Or(ctx, c.pool).ListSources(ctx)
	out := []api.Source{}
	for _, s := range rows {
		out = append(out, toSource(s))
	}
	return out, err
}

// fetch reads s's repository. A test puts another reader in Git.
func (c *Catalog) fetch(ctx context.Context, s db.Source) (source.Commit, map[db.ProjectNamedParams]source.Files, error) {
	r := source.Remote{URL: s.Url, Ref: s.Ref, User: s.Username, HostKey: s.HostKey, AllowPrivate: s.Private}
	if len(s.Credential) > 0 {
		secret := ludus.Unseal(c.secret, s.Credential, s.Url)
		if secret == "" {
			return source.Commit{}, nil, refused("Guildhall cannot read this repository's credential any more: unlink it and link it again")
		}
		if strings.HasPrefix(s.Url, "https://") {
			r.Token = secret
		} else {
			r.Key = []byte(secret)
		}
	}
	commit, files, err := c.Git(ctx, r)
	if err != nil {
		var key *source.HostKeyError
		if errors.As(err, &key) {
			return commit, nil, err
		}
		return commit, nil, refused("%s", err)
	}
	found, err := split(files)
	return commit, found, err
}

// Link links a repository and makes its Courses and Range designs projects, read-only here. An Admin's may be on a
// private network.
func (c *Catalog) Link(ctx context.Context, p db.Person, req api.SourceLink) (int64, []api.Imported, error) {
	s := db.AddSourceParams{Url: strings.TrimSpace(req.URL), Ref: strings.TrimSpace(req.Ref), Private: p.IsAdmin, Username: strings.TrimSpace(req.User), HostKey: req.HostKey, LinkedBy: p.ID, CreatedBy: p.Email}
	if req.Secret != "" {
		sealed, err := ludus.Seal(c.secret, req.Secret, s.Url)
		if err != nil {
			return 0, nil, err
		}
		s.Credential = sealed
	}
	all, err := db.New(c.pool).ListSources(ctx)
	if err != nil {
		return 0, nil, err
	}
	if slices.ContainsFunc(all, func(o db.Source) bool { return o.Url == s.Url && o.Ref == s.Ref }) {
		return 0, nil, refused("that repository is linked already: pull it, or unlink it first")
	}
	row := db.Source{Url: s.Url, Ref: s.Ref, Private: s.Private, Username: s.Username, Credential: s.Credential, HostKey: s.HostKey}
	commit, found, err := c.fetch(ctx, row)
	if err != nil {
		return 0, nil, err
	}
	var out []api.Imported
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		if row, err = q.AddSource(ctx, s); err != nil {
			return err
		}
		out, err = pulled(ctx, q, p, row, commit, found)
		return err
	})
	return row.ID, out, err
}

func pulled(ctx context.Context, q *db.Queries, p db.Person, s db.Source, commit source.Commit, found map[db.ProjectNamedParams]source.Files) ([]api.Imported, error) {
	out, err := importAll(ctx, q, p, found, origin{note: clip(cmpOr(commit.Message, "Pulled"), maxMessage), commit: commit.ID, emails: strings.ToLower(strings.Join(commit.Emails, "\n")), source: sql.NullInt64{Int64: s.ID, Valid: true}, linkedBy: s.LinkedBy, linkedEmail: s.CreatedBy, leftOut: commit.LeftOut})
	if err != nil {
		return nil, err
	}
	// The author is bounded where it is read, and stays whole: erasing a person finds it by <email>.
	return out, q.SourcePulled(ctx, db.SourcePulledParams{ID: s.ID, CommitID: commit.ID, CommitAuthor: commit.Author, CommitMessage: clip(commit.Message, maxLine)})
}

// Pull reads a linked repository again, each changed project getting a revision by p.
func (c *Catalog) Pull(ctx context.Context, p db.Person, id int64) ([]api.Imported, error) {
	s, err := db.New(c.pool).GetSource(ctx, id)
	if err != nil {
		return nil, db.NoRow(err, ErrNoSource)
	}
	commit, found, err := c.fetch(ctx, s)
	var out []api.Imported
	if err == nil {
		err = c.pool.Write(ctx, func(q *db.Queries) error {
			s, err := q.GetSource(ctx, id)
			if errors.Is(err, sql.ErrNoRows) { // unlinked meanwhile
				return ErrNoSource
			} else if err != nil {
				return err
			}
			out, err = pulled(ctx, q, p, s, commit, found)
			return err
		})
	}
	if err != nil && ctx.Err() == nil {
		return nil, errors.Join(err, c.pool.Write(ctx, func(q *db.Queries) error {
			return q.SourceProblem(ctx, db.SourceProblemParams{ID: id, Problem: clip(err.Error(), maxDiag)})
		}))
	}
	return out, err
}

// Unlink forgets a linked repository and its credential. Its projects stay, to be changed here.
func (c *Catalog) Unlink(ctx context.Context, id int64) (db.Source, error) {
	var s db.Source
	err := c.pool.Write(ctx, func(q *db.Queries) (err error) {
		if s, err = q.GetSource(ctx, id); err != nil {
			return db.NoRow(err, ErrNoSource)
		}
		return errors.Join(q.UnlinkProjects(ctx, sql.NullInt64{Int64: id, Valid: true}), q.DeleteSource(ctx, id))
	})
	return s, err
}
