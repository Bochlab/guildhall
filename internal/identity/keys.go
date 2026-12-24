package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/db"
)

// An API key lets a program, such as an AI agent, work in the Forge as the person who made it, with fewer rights than
// they have (server.keyRoutes). Guildhall keeps only its hash, and it stops working when it ends or its person may not
// sign in any more.

// KeyPrefix starts every API key, so one is told from other bearer tokens, and found by secret scanners.
const KeyPrefix = "guildhall_key_"

// MaxKeyDays is the longest an API key works.
const MaxKeyDays = 365

var (
	ErrBadKey = errors.New("a key needs a name of at most 60 characters, and 1 to 365 days to work")
	ErrNoKey  = errors.New("this API key is unknown, has ended, or its person may not sign in or has not for 30 days")
)

// ssoWithin is how long an API key goes on without its person, who has no password, signing in through the identity
// provider: who may no longer sign in there has no other way to lose it.
const ssoWithin = 30 * 24 * time.Hour

func keyHash(key string) []byte {
	s := sha256.Sum256([]byte(key)) // random, so a fast hash is enough
	return s[:]
}

// NewKey makes an API key for person that works for days, and returns it: it is never shown again.
func (id *Identity) NewKey(ctx context.Context, person int64, name string, days int) (string, db.ApiKey, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsAny(name, "\x00\r\n") || days < 1 || days > MaxKeyDays {
		return "", db.ApiKey{}, ErrBadKey
	}
	key := KeyPrefix + rand.Text() + rand.Text()
	row, err := id.q.AddKey(ctx, db.AddKeyParams{PersonID: person, Name: name, Hash: keyHash(key), ExpiresAt: db.At(id.now().Add(time.Duration(days) * 24 * time.Hour))})
	return key, row, err
}

// KeyPerson is who holds key now.
func (id *Identity) KeyPerson(ctx context.Context, key string) (Person, error) {
	now := id.now()
	r, err := id.q.PersonOfKey(ctx, db.PersonOfKeyParams{Hash: keyHash(key), Now: db.At(now), SsoSince: db.At(now.Add(-ssoWithin))})
	if err != nil {
		return Person{}, db.NoRow(err, ErrNoKey)
	}
	if !r.UsedAt.Valid || now.Sub(r.UsedAt.Time) > time.Minute { // not a write for each request
		if err := id.q.KeyUsed(ctx, db.KeyUsedParams{ID: r.KeyID, UsedAt: db.At(now)}); err != nil {
			return Person{}, err
		}
	}
	return id.q.GetPerson(ctx, r.ID)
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
