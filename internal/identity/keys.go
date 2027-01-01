package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/db"
)

// An API key lets a program, such as an AI agent, work as the person who made it, in the Forge or in their Organizations,
// with fewer rights than they have (server.keyRoutes). Guildhall keeps only its hash, and it stops working when it ends or its person may not
// sign in any more.

// KeyPrefix starts every API key, so one is told from other bearer tokens, and found by secret scanners.
const KeyPrefix = "guildhall_key_"

// MaxKeyDays is the longest an API key works.
const MaxKeyDays = 365

// What a key opens: one thing, so that one that leaks does not open the rest.
const (
	OpensForge    = "forge"
	OpensOrgLook  = "org-look" // looks at the Organizations its person is in, as everybody in them does
	OpensOrg      = "org"      // reads the Organizations its person runs
	OpensOrgEdit  = "org-edit" // and changes them
	OpensSettings = "settings" // reads Guildhall's settings, and changes those that are safe to, for an Admin
)

var (
	ErrBadKey = errors.New("a key needs a name of at most 60 characters, 1 to 365 days to work, and one thing it opens: forge, org-look, org, org-edit or settings")
	ErrNoKey  = errors.New("this API key is unknown, has ended, or its person may not sign in or has not for 30 days")
)

// ssoWithin is how long an API key goes on without its person, who has no password, signing in through the identity
// provider: who may no longer sign in there has no other way to lose it.
const ssoWithin = 30 * 24 * time.Hour

func keyHash(key string) []byte {
	s := sha256.Sum256([]byte(key)) // random, so a fast hash is enough
	return s[:]
}

// NewKey makes an API key for person that opens one thing for days, and returns it: it is never shown again.
func (id *Identity) NewKey(ctx context.Context, person int64, name, opens string, days int) (string, db.ApiKey, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsAny(name, "\x00\r\n") || days < 1 || days > MaxKeyDays || !slices.Contains([]string{OpensForge, OpensOrgLook, OpensOrg, OpensOrgEdit, OpensSettings}, opens) {
		return "", db.ApiKey{}, ErrBadKey
	}
	key := KeyPrefix + rand.Text() + rand.Text()
	row, err := id.q.AddKey(ctx, db.AddKeyParams{PersonID: person, Name: name, Opens: opens, Hash: keyHash(key), ExpiresAt: db.At(id.now().Add(time.Duration(days) * 24 * time.Hour))})
	return key, row, err
}

// ByKey is who holds key now and what it opens. It is their login with fewer rights: they are an Owner only with a key for
// the Organizations they run, and never a trainer, who decides about people.
func (id *Identity) ByKey(ctx context.Context, key string) (Login, string, error) {
	now, q := id.now(), db.Or(ctx, id.pool)
	r, err := q.PersonOfKey(ctx, db.PersonOfKeyParams{Hash: keyHash(key), Now: db.At(now), SsoSince: db.At(now.Add(-ssoWithin))})
	if err != nil {
		return Login{}, "", db.NoRow(err, ErrNoKey)
	}
	if !r.UsedAt.Valid || now.Sub(r.UsedAt.Time) > time.Minute { // not a write for each request
		if err := q.KeyUsed(ctx, db.KeyUsedParams{ID: r.KeyID, UsedAt: db.At(now)}); err != nil {
			return Login{}, "", err
		}
	}
	p, err := q.GetPerson(ctx, r.ID)
	owner := (r.Opens == OpensOrg || r.Opens == OpensOrgEdit) && r.Owns
	member := r.Opens == OpensOrgLook && r.Belongs
	return Login{Person: p, Roles: RolesOf(p, owner, false), Owner: owner, Member: member, Everywhere: owner && p.IsAdmin}, r.Opens, err
}

// Keys lists person's API keys.
func (id *Identity) Keys(ctx context.Context, person int64) ([]db.ApiKey, error) {
	return id.q.ListKeys(ctx, person)
}

// EndKey ends API key key of person.
func (id *Identity) EndKey(ctx context.Context, person, key int64) error {
	n, err := id.q.DeleteKey(ctx, db.DeleteKeyParams{ID: key, PersonID: person})
	if err == nil && n == 0 {
		err = ErrNoKey
	}
	return err
}
