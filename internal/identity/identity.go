// Package identity owns accounts, passwords, sessions, and first-Admin setup.
package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
)

const SessionTTL = 12 * time.Hour

var (
	ErrSetupDone   = errors.New("setup is already done")
	ErrBadAvatar   = errors.New("an avatar is a name of up to 32 lowercase letters, digits, and dashes")
	ErrBadToken    = errors.New("wrong setup token")
	ErrBadLogin    = errors.New("wrong email or password")
	ErrNoSession   = errors.New("not logged in")
	ErrBadEmail    = errors.New("enter a valid email address")
	ErrBadPassword = errors.New("passwords need at least 12 characters")
	ErrHasAccount  = errors.New("this person already has an account")
	ErrBadInvite   = errors.New("this invite link is not valid: it was used, replaced, or expired; ask for a new one")
	ErrDisabled    = errors.New("this account is disabled")
	ErrNoPerson    = errors.New("no such person")
	ErrSelf        = errors.New("you cannot remove your own Admin role or disable yourself")
	ErrTooMany     = errors.New("too many failed logins for this email; try again in 15 minutes")
	ErrBusy        = errors.New("sign-in is busy; try again in a few seconds")
	ErrStale       = errors.New("the password was changed meanwhile; sign in again with the new one")
	ErrNotAdmin    = errors.New("only Admins can do this")
	ErrDeleting    = errors.New("this person is being deleted")
	ErrOfLMS       = errors.New("this account belongs to another LMS: it has no role, Class or sign-in of its own here")
	ErrInvited     = errors.New("this person has not set a password from their invite yet; grant roles once they have")
)

// How many days an invite link works, unless whoever makes it asks for another number, and the most they may ask for. A
// class is often invited a week or two before it begins.
const (
	InviteDays    = 14
	MaxInviteDays = 30
)

type Person = db.Person

type Identity struct {
	pool       *db.DB
	q          *db.Queries
	sessionKey []byte
	dummyHash  string     // checked when the email is unknown, so timing does not reveal accounts
	oidc       *oidcLogin // nil when OIDC is off

	now func() time.Time // Guildhall's clock; tests move it on

	limits SignInLimits
	hashes chan struct{} // one token per password check running
	queued atomic.Int64  // sign-ins waiting for a password check

	mu        sync.Mutex
	setupFile string                // the one-use first-Admin setup file (UseSetupFile); empty: no setup
	waits     map[string]int        // of queued, those of each client
	failures  map[[32]byte]failures // failed logins by the SHA-256 of what they are counted on: a fixed size whatever was sent
}

// Failed logins are limited per client and email, so a stranger elsewhere cannot lock a person out and a classroom behind
// one address is limited person by person. The client is the real one behind a trusted proxy (GUILDHALL_TRUSTED_PROXIES);
// behind an untrusted one every client shares the proxy's address and the limit is per email.
//
// Whoever has many addresses is held by a second limit, on the email alone. It would lock its person out too, so a client
// the person signed in from within placeKept is outside it: it meets the first limit only, and its failures do not count
// to the second. The failures are kept in memory, per process, the clients in the database, as a restart in the middle of
// an attack must not lock the person out.
const (
	maxFailures      = 10
	maxEmailFailures = 50
	failureWindow    = 15 * time.Minute
	placeKept        = 30 * 24 * time.Hour
)

// limit is what failures are counted on, and how many it takes.
type limit struct {
	key [32]byte
	max int
}

// SignInLimits bound the work sign-ins can make Guildhall do. A password check costs about 19 MiB and a
// core for tens of milliseconds on purpose (argon2id), so only a few run at once, a bounded number of sign-ins wait
// their turn for a bounded time, and the rest are told to try again. Failures are kept for at most Buckets
// emails and pairs of a client and an email: when full, an expired one goes first, then the one with the fewest failures, oldest first,
// so a flood of new names cannot free a limited person.
type SignInLimits struct {
	Hashes  int           // password checks at once
	Waiting int           // sign-ins that may wait for a check
	Wait    time.Duration // how long one waits before it is told to try again
	Buckets int           // emails, and pairs of a client and an email, whose failures are kept
}

// DefaultSignInLimits let a class of a few hundred sign in at once on a small server, about 76 MiB of checks at most.
var DefaultSignInLimits = SignInLimits{Hashes: 4, Waiting: 512, Wait: 10 * time.Second, Buckets: 100_000}

// LimitSignIn sets the sign-in limits; call it before serving. New uses DefaultSignInLimits.
func (id *Identity) LimitSignIn(l SignInLimits) {
	id.limits = l
	id.hashes = make(chan struct{}, max(l.Hashes, 1))
}

// checking runs a password check, or answers ErrBusy when none is free in time. A busy sign-in checked nothing, so
// it counts as no failure. The limits are checked again once the turn comes, and check records its
// failure before the next one starts, so sign-ins that waited meet the limits as they stand (ErrTooMany).
// At most half the places to wait are one client's, so whoever fills them leaves room for everyone else; an empty client,
// Setup's, is not counted.
func (id *Identity) checking(ctx context.Context, client string, limits []limit, check func()) error {
	select {
	case id.hashes <- struct{}{}:
	default:
		if client != "" {
			if !id.queue(client) {
				return ErrBusy
			}
			defer id.unqueue(client)
		}
		if id.queued.Add(1) > int64(id.limits.Waiting) {
			id.queued.Add(-1)
			return ErrBusy
		}
		t := time.NewTimer(id.limits.Wait)
		defer t.Stop()
		select {
		case id.hashes <- struct{}{}:
			id.queued.Add(-1)
		case <-t.C:
			id.queued.Add(-1)
			return ErrBusy
		case <-ctx.Done():
			id.queued.Add(-1)
			return ctx.Err()
		}
	}
	defer func() { <-id.hashes }()
	if len(limits) > 0 && !id.allowed(limits...) { // Setup has none, and holds id.mu
		return ErrTooMany
	}
	check()
	return nil
}

// queue takes one of client's places to wait for a password check, if it has one left; unqueue gives it back.
func (id *Identity) queue(client string) bool {
	id.mu.Lock()
	defer id.mu.Unlock()
	if id.waits[client] >= (id.limits.Waiting+1)/2 {
		return false
	}
	if id.waits == nil {
		id.waits = map[string]int{}
	}
	id.waits[client]++
	return true
}

func (id *Identity) unqueue(client string) {
	id.mu.Lock()
	defer id.mu.Unlock()
	if id.waits[client]--; id.waits[client] <= 0 {
		delete(id.waits, client)
	}
}

type failures struct {
	n     int
	since time.Time
}

// New returns the identity module. First-Admin setup needs its file (UseSetupFile).
func New(ctx context.Context, pool *db.DB, sessionKey []byte) (*Identity, error) {
	id := &Identity{pool: pool, q: db.New(pool), sessionKey: sessionKey, dummyHash: hashPassword(rand.Text()), now: time.Now}
	id.LimitSignIn(DefaultSignInLimits)
	return id, nil
}

// UseClock sets the clock sessions and sign-in limits are measured on; tests move it on. The default is time.Now.
func (id *Identity) UseClock(now func() time.Time) { id.now = now }

// LoginEnds is when a login made now runs out.
func (id *Identity) LoginEnds() time.Time { return id.now().Add(SessionTTL) }

func (id *Identity) SetupNeeded(ctx context.Context) (bool, error) {
	n, err := id.q.CountPeople(ctx)
	return n == 0, err
}

// Setup creates the first Admin. It works once, and only with the token in the setup file as it is now, which it
// removes once the Admin exists. alone says that nobody else has to approve what someone releases.
func (id *Identity) Setup(ctx context.Context, token, email, password string, alone bool) (Person, error) {
	id.mu.Lock()
	defer id.mu.Unlock()
	if needed, err := id.SetupNeeded(ctx); err != nil {
		return Person{}, err
	} else if !needed {
		return Person{}, ErrSetupDone
	}
	if err := id.setupTokenIs(token); err != nil {
		return Person{}, err
	}
	email, err := cleanEmail(email)
	if err != nil {
		return Person{}, err
	}
	if !longEnough(password) {
		return Person{}, ErrBadPassword
	}
	var hash string
	if err := id.checking(ctx, "", nil, func() { hash = hashPassword(password) }); err != nil {
		return Person{}, err
	}
	// In turn with the setup-token command (lockSetup): still no one, and the token still the file's, when the Admin
	// is made. A rotation that came first refuses this token; one that comes after finds the Admin and makes no file.
	unlock, err := lockSetup(id.setupFile)
	if err != nil {
		return Person{}, err
	}
	defer unlock()
	if err := id.setupTokenIs(token); err != nil {
		return Person{}, err
	}
	// Committed even when the request has gone, and the file removed only once the Admin is kept: until then the
	// token stays usable. A file a failed remove leaves is spent (setup is done) and goes at the next start.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var p Person
	if err := id.pool.Write(ctx, func(q *db.Queries) error {
		if n, err := q.CountPeople(ctx); err != nil {
			return err
		} else if n > 0 {
			return ErrSetupDone
		}
		if p, err = q.CreatePerson(ctx, db.CreatePersonParams{Email: email, PasswordHash: hash}); err != nil {
			return err
		}
		return q.SetSecondPerson(ctx, !alone)
	}); err != nil {
		return Person{}, err
	}
	_ = os.Remove(id.setupFile)
	return p, nil
}

// setupTokenIs checks token against the setup file as it is now.
func (id *Identity) setupTokenIs(token string) error {
	want, err := readSetupFile(id.setupFile)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, errBadSetupFile) || errors.Is(err, errExposedSetupFile) {
		return ErrNoSetupToken
	} else if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(want)) != 1 {
		return ErrBadToken
	}
	return nil
}

// Login checks the password and returns a new session token. client is where the request came from, as the limits count
// it: one that has many addresses is one client.
func (id *Identity) Login(ctx context.Context, client, email, password string) (string, Person, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	limits := []limit{fromClient(client, email)}
	if !id.allowed(limits...) {
		return "", Person{}, ErrTooMany
	}
	p, err := id.q.GetPersonByEmail(ctx, email)
	hash := p.PasswordHash
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", Person{}, err
	}
	if hash == "" { // nobody's, or of someone without a password: checked all the same, so timing does not tell which
		hash = id.dummyHash
	}
	place, now := id.place(client), id.now()
	last, err := id.q.SignedInFrom(ctx, db.SignedInFromParams{PersonID: p.ID, Place: place}) // asked for an unknown email too: it takes as long
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", Person{}, err
	}
	if !last.Valid || now.Sub(last.Time) > placeKept {
		limits = append(limits, limit{sha256.Sum256([]byte("email " + email)), maxEmailFailures})
		if !id.allowed(limits...) {
			return "", Person{}, ErrTooMany
		}
	}
	var ok bool
	if err := id.checking(ctx, client, limits, func() {
		if ok = checkPassword(hash, password) && p.PasswordHash != ""; !ok {
			id.failed(limits...)
		}
	}); err != nil {
		return "", Person{}, err
	}
	if !ok {
		return "", Person{}, ErrBadLogin
	}
	if p.Disabled {
		return "", Person{}, ErrDisabled
	}
	id.forgive(client, email)
	if !last.Valid || now.Sub(last.Time) > 24*time.Hour { // not a write for each sign-in
		if err := id.q.KeepSignInPlace(ctx, db.KeepSignInPlaceParams{PersonID: p.ID, Place: place, At: db.At(now)}); err != nil {
			return "", Person{}, err
		}
	}
	return id.session(ctx, p)
}

// fromClient is the limit on what one client fails for one email.
func fromClient(client, email string) limit {
	return limit{sha256.Sum256([]byte(client + " " + email)), maxFailures}
}

// place is what the database keeps of a client that someone signed in from.
func (id *Identity) place(client string) []byte { return id.hash("sign-in from " + client) }

// forgive forgets what a client failed for an email, once its person signed in there. What counts on the email alone
// stays: it is an attacker's.
func (id *Identity) forgive(client, email string) {
	id.mu.Lock()
	defer id.mu.Unlock()
	delete(id.failures, fromClient(client, email).key)
}

// byLink signs in, from client, whoever just set a password by a link: that proves who they are as a password does, so
// the limits treat them alike.
func (id *Identity) byLink(ctx context.Context, q *db.Queries, client string, p Person) (string, Person, error) {
	if err := q.KeepSignInPlace(ctx, db.KeepSignInPlaceParams{PersonID: p.ID, Place: id.place(client), At: db.At(id.now())}); err != nil {
		return "", Person{}, err
	}
	id.forgive(client, p.Email)
	return id.sessionIn(ctx, q, p)
}

// endedKept is how long an API key that ran out stays in the database: its owner sees on their Profile why their agent is
// refused.
const endedKept = 30 * 24 * time.Hour

// Sweeps is the background work of this package. A write has every open page looked at anew, so it is done seldom.
func (id *Identity) Sweeps() []jobs.Sweep {
	return []jobs.Sweep{{Name: "ended logins and API keys", Every: time.Hour, Run: id.forgetEnded}}
}

// forgetEnded deletes the logins that ran out a day ago, the API keys that did so endedKept ago, and the places a person
// has not signed in from for placeKept: none of them opens anything any more.
func (id *Identity) forgetEnded(ctx context.Context) error {
	now := id.now()
	return id.pool.Write(ctx, func(q *db.Queries) error {
		return errors.Join(q.ForgetSessions(ctx, db.At(now.Add(-24*time.Hour))), q.ForgetKeys(ctx, db.At(now.Add(-endedKept))),
			q.ForgetSignInPlaces(ctx, db.At(now.Add(-placeKept))))
	})
}

// allowed reports whether none of limits is reached.
func (id *Identity) allowed(limits ...limit) bool {
	id.mu.Lock()
	defer id.mu.Unlock()
	return !slices.ContainsFunc(limits, func(l limit) bool {
		f := id.failures[l.key]
		return f.n >= l.max && id.now().Sub(f.since) <= failureWindow
	})
}

// failed counts one failure on each of limits.
func (id *Identity) failed(limits ...limit) {
	id.mu.Lock()
	defer id.mu.Unlock()
	for _, l := range limits {
		id.count(l.key, id.now())
	}
}

// count counts a failure on key. id.mu is held.
func (id *Identity) count(key [32]byte, now time.Time) {
	if id.failures == nil {
		id.failures = map[[32]byte]failures{}
	}
	f, known := id.failures[key]
	if !known && len(id.failures) >= max(id.limits.Buckets, 1) {
		maps.DeleteFunc(id.failures, func(_ [32]byte, f failures) bool { return now.Sub(f.since) > failureWindow })
		for len(id.failures) >= max(id.limits.Buckets, 1) {
			delete(id.failures, id.leastFailed())
		}
	}
	if now.Sub(f.since) > failureWindow {
		f = failures{since: now}
	}
	f.n++
	id.failures[key] = f
}

// leastFailed is the kept limit to forget first: the fewest failures, then the oldest. id.mu is held.
func (id *Identity) leastFailed() [32]byte {
	var key [32]byte
	var least failures
	first := true
	for k, f := range id.failures {
		if first || f.n < least.n || f.n == least.n && f.since.Before(least.since) {
			key, least, first = k, f, false
		}
	}
	return key
}

// session stores a new login for p as the sign-in found them. A disable or password change that lands while the
// sign-in runs refuses it, so no login from before such a change can work again.
func (id *Identity) session(ctx context.Context, p Person) (string, Person, error) {
	return id.sessionIn(ctx, id.q, p)
}

// maxLogins is how many logins a person has at once: one more ends the oldest, so signing in in a loop keeps few rows.
const maxLogins = 20

// sessionIn is session with the queries of a transaction.
func (id *Identity) sessionIn(ctx context.Context, q *db.Queries, p Person) (string, Person, error) {
	token := rand.Text()
	n, err := q.CreateSession(ctx, db.CreateSessionParams{
		TokenHash:    id.hash(token),
		PersonID:     p.ID,
		ExpiresAt:    db.At(id.LoginEnds()),
		PasswordHash: p.PasswordHash,
	})
	if err != nil {
		return "", Person{}, err
	}
	if n == 0 {
		if now, err := q.GetPerson(ctx, p.ID); err == nil && now.Disabled {
			return "", Person{}, ErrDisabled
		}
		return "", Person{}, ErrBadLogin
	}
	return token, p, q.DropOldSessions(ctx, db.DropOldSessionsParams{PersonID: p.ID, Keep: maxLogins})
}

// LoginKey is the key Guildhall stores a login under. It names the login without being one: a delivery on the publisher
// site keeps it, so whatever ends the login ends the delivery too.
func (id *Identity) LoginKey(token string) []byte { return id.hash(token) }

// PersonByLogin returns who holds the live login stored under key (LoginKey): ErrNoSession once it ended, expired, or
// its person was disabled.
func (id *Identity) PersonByLogin(ctx context.Context, key []byte) (Person, error) {
	if len(key) == 0 {
		return Person{}, ErrNoSession
	}
	l, err := id.login(ctx, key)
	return l.Person, err
}

// Person returns who holds a live session token, with the rights they work with now.
func (id *Identity) Person(ctx context.Context, token string) (Person, error) {
	l, err := id.Session(ctx, token)
	return l.Person, err
}

// Invite records a new person, a Trainee, and returns the token for their invite link, which works for days.
// Inviting someone again who has not set a password yet replaces their link; they stay the invite of whoever made the first.
// It takes part in the transaction ctx carries (db.InTx).
func (id *Identity) Invite(ctx context.Context, actor Person, email string, days int) (string, Person, error) {
	email, err := cleanEmail(email)
	if err != nil {
		return "", Person{}, err
	}
	token := rand.Text()
	p, err := db.Or(ctx, id.pool).InvitePerson(ctx, db.InvitePersonParams{Email: email, InviteHash: id.hash(token),
		InviteExpiresAt: db.At(time.Now().AddDate(0, 0, days)), InvitedBy: sql.NullInt64{Int64: actor.ID, Valid: true}})
	if errors.Is(err, sql.ErrNoRows) {
		return "", Person{}, ErrHasAccount
	}
	return token, p, err
}

// AcceptInvite sets the invited person's password, ends the invite, and logs them in.
func (id *Identity) AcceptInvite(ctx context.Context, client, token, password string) (string, Person, error) {
	if !longEnough(password) {
		return "", Person{}, ErrBadPassword
	}
	// Looked up first: a link that is none costs no password hash.
	if open, err := id.q.InviteOpen(ctx, db.InviteOpenParams{InviteHash: id.hash(token), Now: db.At(time.Now())}); err != nil {
		return "", Person{}, err
	} else if !open {
		return "", Person{}, ErrBadInvite
	}
	var hash string
	if err := id.checking(ctx, client, nil, func() { hash = hashPassword(password) }); err != nil {
		return "", Person{}, err
	}
	p, err := id.q.AcceptInvite(ctx, db.AcceptInviteParams{InviteHash: id.hash(token), PasswordHash: hash, Now: db.At(time.Now())})
	if err != nil {
		return "", Person{}, db.NoRow(err, ErrBadInvite)
	}
	return id.byLink(ctx, id.q, client, p)
}

func (id *Identity) People(ctx context.Context) ([]Person, error) { return id.q.ListPeople(ctx) }

// Roles are what an Admin gives a person beyond a Trainee's rights. What holds for any role, such as the wait for an
// invite to be used, compares it as a whole, so a role added here is covered.
type Roles struct{ Admin, Instructor, Author bool }

// Update sets a person's roles and whether they are disabled. Disabling ends their sessions at once.
// actor may not remove their own Admin role or disable themselves, so an Admin always remains.
func (id *Identity) Update(ctx context.Context, actor Person, personID int64, roles Roles, disabled bool) (Person, error) {
	if personID == actor.ID && (!roles.Admin || disabled) {
		return Person{}, ErrSelf
	}
	// Whoever holds an invite link gets the account, so roles wait until the person has used it.
	if p, err := id.q.GetPerson(ctx, personID); errors.Is(err, sql.ErrNoRows) {
		return Person{}, ErrNoPerson
	} else if err != nil {
		return Person{}, err
	} else if p.LmsID.Valid && roles != (Roles{}) {
		return Person{}, ErrOfLMS
	} else if p.InviteHash != nil && roles != (Roles{}) {
		return Person{}, ErrInvited
	} else if p.Deleting {
		return Person{}, ErrDeleting
	}
	// A disable and the end of the person's logins commit together: a disabled person's logins already stop working,
	// but they would work again on Enable if they were left.
	if err := id.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		// The actor must still be an enabled Admin once this change's turn comes. As no one changes
		// themselves (ErrSelf), the actor remains an enabled Admin after this change.
		if err := stillAdmin(ctx, q, actor); err != nil {
			return err
		}
		if err := q.KeepStaffSittings(ctx, personID); err != nil {
			return err
		}
		if err := q.SetRoles(ctx, db.SetRolesParams{ID: personID, IsAdmin: roles.Admin, IsInstructor: roles.Instructor, IsAuthor: roles.Author, Disabled: disabled}); err != nil {
			return err
		}
		if disabled {
			if err := errors.Join(q.DeletePersonSessions(ctx, personID), q.DeletePersonKeys(ctx, personID)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return Person{}, err
	}
	p, err := id.q.GetPerson(ctx, personID)
	if errors.Is(err, sql.ErrNoRows) {
		return Person{}, ErrNoPerson
	}
	return p, err
}

// stillAdmin refuses an actor who was disabled or lost the role since their request was let in. In a Tx.
func stillAdmin(ctx context.Context, q *db.Queries, actor Person) error {
	a, err := q.GetPerson(ctx, actor.ID)
	if err == nil && (!a.IsAdmin || a.Disabled || a.Deleting) {
		err = ErrNotAdmin
	}
	return err
}

// ChangePassword sets p's password after checking the current one, and ends p's other sessions.
func (id *Identity) ChangePassword(ctx context.Context, p Person, sessionToken, current, password string) error {
	if !longEnough(password) {
		return ErrBadPassword
	}
	var ok bool
	var hash string
	if err := id.checking(ctx, fmt.Sprintf("person %d", p.ID), nil, func() {
		if ok = checkPassword(p.PasswordHash, current); ok {
			hash = hashPassword(password)
		}
	}); err != nil {
		return err
	}
	if !ok {
		return ErrBadLogin
	}
	// The new password and the end of the other logins commit together.
	return id.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if n, err := q.SetPassword(ctx, db.SetPasswordParams{ID: p.ID, NewHash: hash, CheckedHash: p.PasswordHash}); err != nil {
			return err
		} else if n == 0 {
			return ErrStale // another change won; this one changes and ends nothing
		}
		return q.DeleteOtherSessions(ctx, db.DeleteOtherSessionsParams{PersonID: p.ID, TokenHash: id.hash(sessionToken)})
	})
}

// avatarName is a plain avatar name, as the UI's art/avatars files are named; empty is the default.
var avatarName = regexp.MustCompile(`^([a-z0-9]+(-[a-z0-9]+)*)?$`)

// SetAvatar records the avatar p picked; it is a file name in the UI, so only a plain name of at most 32 characters.
func (id *Identity) SetAvatar(ctx context.Context, p Person, avatar string) error {
	if len(avatar) > 32 || !avatarName.MatchString(avatar) {
		return ErrBadAvatar
	}
	return id.q.SetAvatar(ctx, db.SetAvatarParams{ID: p.ID, Avatar: avatar})
}

// maxName is the longest name of a person, in characters.
const maxName = 80

// ErrBadName refuses a name nobody could read as one.
var ErrBadName = fmt.Errorf("a name is one line of at most %d characters, without an @", maxName)

// CleanName is a person's name as Guildhall keeps it. It may be empty, and never looks like an email address: a page shows
// the name where another person's address stands without one.
func CleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > maxName || strings.Contains(name, "@") || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", ErrBadName
	}
	return name, nil
}

// SetName records how the person is shown; empty shows their email's first part.
func (id *Identity) SetName(ctx context.Context, personID int64, name string) (Person, error) {
	name, err := CleanName(name)
	if err != nil {
		return Person{}, err
	}
	p, err := id.q.SetName(ctx, db.SetNameParams{ID: personID, Name: name})
	return p, db.NoRow(err, ErrNoPerson)
}

// Names are the names people chose, of those p meets by email: Instructors and Admins read everyone's, an Author those of
// all staff, and anybody those of who assigned something to them.
func (id *Identity) Names(ctx context.Context, p Person) ([]api.Named, error) {
	rows, err := id.q.NamesFor(ctx, db.NamesForParams{Everyone: p.IsAdmin || p.IsInstructor, Staff: p.IsAuthor, PersonID: p.ID})
	out := make([]api.Named, 0, len(rows))
	for _, r := range rows {
		out = append(out, api.Named{Email: r.Email, Name: r.Name})
	}
	return out, err
}

// RevokeAll ends every login except the one holding keep, the Admin who asked, and returns how many live ones it
// ended (expired ones go too, uncounted). Each person signs in again; the ended logins never work again.
func (id *Identity) RevokeAll(ctx context.Context, keep string) (int64, error) {
	var n int64
	err := id.pool.Write(ctx, func(q *db.Queries) (err error) {
		if n, err = q.CountOtherSessions(ctx, db.CountOtherSessionsParams{Keep: id.hash(keep), Now: db.At(id.now())}); err != nil {
			return err
		}
		return errors.Join(q.DeleteEveryOtherSession(ctx, id.hash(keep)), q.DeleteEveryKey(ctx))
	})
	return n, err
}

// Logout ends the login token stands for and returns whose it was. ErrNoSession: it had already ended. Any other error
// means it may not have ended, and the caller says so.
func (id *Identity) Logout(ctx context.Context, token string) (email string, err error) {
	email, err = id.q.EndSession(ctx, id.hash(token))
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSession
	}
	return email, err
}

// hash keys stored session tokens with the session key, so a database copy holds no usable sessions.
func (id *Identity) hash(token string) []byte {
	m := hmac.New(sha256.New, id.sessionKey)
	m.Write([]byte(token))
	return m.Sum(nil)
}

func longEnough(password string) bool { return len(password) >= 12 }

// ValidEmail is s as Guildhall keeps an address (trimmed, lower case) and whether it is one.
func ValidEmail(s string) (string, bool) {
	e, err := cleanEmail(s)
	return e, err == nil
}

func cleanEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return "", ErrBadEmail
	}
	return s, nil
}
