package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/db"
)

// A reset link lets a person who forgot their password set a new one. An Admin makes it on the People page, or whoever
// runs Guildhall makes an Admin's on the host (ResetLinkCommand), and hands it over: Guildhall sends no email.

// ResetTTL is how long a reset link works. It opens an account that is in use, so it is far shorter than an invite.
const ResetTTL = time.Hour

var (
	ErrBadReset     = errors.New("this reset link is not valid: it was used, replaced, or expired; ask for a new one")
	ErrResetInvited = errors.New("this person has not set a password from their invite yet; make a new invite for them")
	ErrResetSSO     = errors.New("this person signs in with single sign-on and has no password here; whoever runs the identity provider lets them back in")
	ErrResetSelf    = errors.New("you change your own password on your Profile page; if you forgot it, ask another Admin for a link, or run guildhall reset-link on the host")
)

// ResetURL is the link itself. The token is in the fragment, so it never reaches a proxy's access log.
func ResetURL(publicURL, token string) string {
	return strings.TrimSuffix(publicURL, "/") + "/reset#" + token
}

// ResetLink makes the token of a link with which a person sets a new password, in place of any before it. Not for the
// actor, whose own password takes the current one, and not for who has none and signs in with single sign-on: it would let
// them in past the identity provider, also after that has shut them out. On the host it does, as for when the provider is
// what broke. Once Guildhall no longer uses that provider, this link is how they get back in.
func (id *Identity) ResetLink(ctx context.Context, actor Person, personID int64) (token string, p Person, err error) {
	if personID == actor.ID {
		return "", Person{}, ErrResetSelf
	}
	err = id.pool.Write(ctx, func(q *db.Queries) error {
		if err := stillAdmin(ctx, q, actor); err != nil {
			return err
		}
		if p, err = q.GetPerson(ctx, personID); err != nil {
			return db.NoRow(err, ErrNoPerson)
		}
		if p.PasswordHash == "" && id.SSOLinked(p) {
			return ErrResetSSO
		}
		token, p, err = openReset(ctx, q, p, id.now())
		return err
	})
	return token, p, err
}

// openReset makes p's reset link. In a Tx, which read p. The token is kept as an API key is, by a hash that needs no
// session key, so the command on the host need not find that one.
func openReset(ctx context.Context, q *db.Queries, p Person, now time.Time) (string, Person, error) {
	switch {
	case p.LmsID.Valid:
		return "", Person{}, ErrOfLMS
	case p.Deleting:
		return "", Person{}, ErrDeleting
	case p.Disabled:
		return "", Person{}, ErrDisabled
	case p.InviteHash != nil:
		return "", Person{}, ErrResetInvited
	}
	token := rand.Text()
	p, err := q.SetResetLink(ctx, db.SetResetLinkParams{ID: p.ID, ResetHash: keyHash(token), ResetExpiresAt: db.At(now.Add(ResetTTL))})
	return token, p, err
}

// ResetPassword sets a new password for whoever the link is for, ends all their logins, and logs them in. Their API keys
// stay, as when they change the password themselves.
func (id *Identity) ResetPassword(ctx context.Context, client, token, password string) (login string, p Person, err error) {
	if !longEnough(password) {
		return "", Person{}, ErrBadPassword
	}
	if open, err := id.q.ResetOpen(ctx, db.ResetOpenParams{ResetHash: keyHash(token), Now: db.At(id.now())}); err != nil {
		return "", Person{}, err
	} else if !open {
		return "", Person{}, ErrBadReset
	}
	var hash string
	if err := id.checking(ctx, client, nil, func() { hash = hashPassword(password) }); err != nil {
		return "", Person{}, err
	}
	// Together, so of two uses at once one wins, and a disable or a newer link comes wholly before or after.
	err = id.pool.Write(ctx, func(q *db.Queries) error {
		if p, err = q.ResetPassword(ctx, db.ResetPasswordParams{ResetHash: keyHash(token), PasswordHash: hash, Now: db.At(id.now())}); err != nil {
			return db.NoRow(err, ErrBadReset)
		}
		if err := q.DeletePersonSessions(ctx, p.ID); err != nil {
			return err
		}
		login, p, err = id.byLink(ctx, q, client, p)
		return err
	})
	if err != nil {
		return "", Person{}, err
	}
	return login, p, nil
}

// ResetLinkCommand is guildhall reset-link <email>: it prints a link with which that Admin sets a new password, also
// while Guildhall runs, as it takes its turn to write in the same database. Everyone else asks an Admin. The link goes
// to stdout alone, and that it was made to the audit. dbURL and dir are as db.Open takes them, publicURL is GUILDHALL_URL.
func ResetLinkCommand(ctx context.Context, args []string, dbURL, dir, publicURL string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: guildhall reset-link <email of an Admin>")
		return 2
	}
	link, p, err := hostResetLink(ctx, args[0], dbURL, dir, publicURL)
	if err != nil {
		fmt.Fprintln(stderr, "guildhall reset-link:", err)
		return 1
	}
	fmt.Fprintf(stderr, "Open this link to set a new password for %s. It works once, until %s. Whoever has it can sign in as them.\n",
		p.Email, p.ResetExpiresAt.Time.Local().Format("2006-01-02 15:04 MST"))
	fmt.Fprintln(stdout, link)
	return 0
}

func hostResetLink(ctx context.Context, email, dbURL, dir, publicURL string) (link string, p Person, err error) {
	if email, err = cleanEmail(email); err != nil {
		return "", Person{}, err
	}
	if publicURL == "" {
		return "", Person{}, errors.New("GUILDHALL_URL is not set, so the link would have no address")
	}
	pool, err := db.Open(ctx, dbURL, dir)
	if err != nil {
		return "", Person{}, err
	}
	defer pool.Close()
	err = pool.Write(ctx, func(q *db.Queries) error {
		people, err := q.ListPeople(ctx)
		if err != nil {
			return err
		}
		admins := slices.DeleteFunc(people, func(p Person) bool { return !p.IsAdmin })
		i := slices.IndexFunc(admins, func(p Person) bool { return p.Email == email })
		if i < 0 {
			var known []string
			for _, a := range admins {
				known = append(known, a.Email)
			}
			return fmt.Errorf("%s is no Admin here (Admins: %s); anyone else gets a link from an Admin, on the People page", email, strings.Join(known, ", "))
		}
		var token string
		if token, p, err = openReset(ctx, q, admins[i], time.Now()); err != nil {
			return err
		}
		link = ResetURL(publicURL, token)
		return audit.New(pool, audit.DefaultKeep).RecordIn(ctx, q, audit.Event{Action: "person.reset_link", Principal: "operator", Target: "person:" + p.Email, Outcome: audit.OK})
	})
	return link, p, err
}
