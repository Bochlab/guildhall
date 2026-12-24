package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/Bochlab/guildhall/internal/db"
)

var (
	ErrNoOIDC      = errors.New("single sign-on is not set up")
	ErrNotAllowed  = errors.New("no account, and not in the allowed group or domain")
	ErrUnverified  = errors.New("email address not verified")
	ErrNotLinked   = errors.New("this account is not linked to that single sign-on identity; an Admin can allow the link")
	ErrNoClaims    = errors.New("the identity provider sent no subject, or no email for a person Guildhall does not know yet")
	ErrSetupNeeded = errors.New("setup is not done")
	errStateDiffer = errors.New("state does not match")
)

// OIDCConfig is the organization's OpenID Connect provider. A person signs in through it as the account linked to
// their issuer and subject. A first sign-in creates an account only for people in AllowedGroup or with an
// email in AllowedDomain; an existing account links only through an open invite or a link an Admin opened.
// AdminGroup grants Admin to people with an account.
type OIDCConfig struct {
	Issuer, ClientID, ClientSecret string
	RedirectURL                    string // GUILDHALL_URL + /api/oidc/callback
	AllowedGroup, AllowedDomain    string
	AdminGroup                     string
}

type oidcLogin struct {
	cfg OIDCConfig

	mu       sync.Mutex
	provider *oidc.Provider // discovered on first use, so an unreachable provider does not stop Guildhall
}

// UseOIDC turns OIDC sign-in on. Call it once, before serving.
func (id *Identity) UseOIDC(cfg OIDCConfig) error {
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.RedirectURL == "" {
		return errors.New("OIDC needs OIDC_ISSUER, OIDC_CLIENT_ID, OIDC_CLIENT_SECRET, and GUILDHALL_URL")
	}
	cfg.AllowedDomain = strings.ToLower(strings.TrimPrefix(cfg.AllowedDomain, "@"))
	id.oidc = &oidcLogin{cfg: cfg}
	return nil
}

func (id *Identity) SSO() bool { return id.oidc != nil }

// SetSSOLink opens or closes a person's single sign-on link. While open, their next sign-in through the configured
// provider with their verified email links that identity to them, replacing any earlier one, and closes the link.
// A link is for one issuer: after OIDC_ISSUER changes, it shows closed and admits nobody.
func (id *Identity) SetSSOLink(ctx context.Context, personID int64, open bool) (Person, error) {
	if id.oidc == nil {
		return Person{}, ErrNoOIDC
	}
	var issuer sql.NullString
	if open {
		issuer = sql.NullString{String: id.oidc.cfg.Issuer, Valid: true}
	}
	p, err := id.q.SetSSOLink(ctx, db.SetSSOLinkParams{ID: personID, Issuer: issuer})
	if errors.Is(err, sql.ErrNoRows) {
		if p, err := id.q.GetPerson(ctx, personID); errors.Is(err, sql.ErrNoRows) {
			return Person{}, ErrNoPerson
		} else if err != nil {
			return Person{}, err
		} else if p.LmsID.Valid {
			return Person{}, ErrOfLMS
		}
		return Person{}, ErrDeleting
	}
	return p, err
}

// SSOLinked reports whether p has an identity linked at the configured issuer, the one that signs them in. An identity
// at an earlier issuer no longer does.
func (id *Identity) SSOLinked(p Person) bool {
	return id.oidc != nil && p.OidcIssuer.Valid && p.OidcIssuer.String == id.oidc.cfg.Issuer
}

// SSOLinkOpen reports whether an Admin's allowance to link p is open for the configured issuer.
func (id *Identity) SSOLinkOpen(p Person) bool {
	return id.oidc != nil && p.SsoLinkIssuer.Valid && p.SsoLinkIssuer.String == id.oidc.cfg.Issuer
}

func (o *oidcLogin) config(ctx context.Context) (*oidc.Provider, oauth2.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider == nil {
		p, err := oidc.NewProvider(ctx, o.cfg.Issuer)
		if err != nil {
			return nil, oauth2.Config{}, fmt.Errorf("OIDC discovery: %w", err)
		}
		o.provider = p
	}
	// No "groups" scope: not standard, and some providers refuse unknown scopes. The provider puts groups in the ID token.
	scopes := []string{oidc.ScopeOpenID, "email"}
	return o.provider, oauth2.Config{ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, RedirectURL: o.cfg.RedirectURL,
		Endpoint: o.provider.Endpoint(), Scopes: scopes}, nil
}

// SSOStart returns the provider URL to send the browser to, and the flow value the browser keeps
// in a cookie until it comes back to SSOFinish.
func (id *Identity) SSOStart(ctx context.Context) (authURL, flow string, err error) {
	if id.oidc == nil {
		return "", "", ErrNoOIDC
	}
	_, cfg, err := id.oidc.config(ctx)
	if err != nil {
		return "", "", err
	}
	state, nonce, verifier := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	return cfg.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), state + "." + nonce + "." + verifier, nil
}

// SSOFinish checks what the provider sent back, signs the person in, and returns a new session token.
// was is the person before this sign-in, nil when it created them.
func (id *Identity) SSOFinish(ctx context.Context, flow, state, code string) (token string, p Person, was *Person, err error) {
	if id.oidc == nil {
		return "", Person{}, nil, ErrNoOIDC
	}
	// The first Admin comes only from the setup page and its token.
	if needed, err := id.SetupNeeded(ctx); err != nil {
		return "", Person{}, nil, err
	} else if needed {
		return "", Person{}, nil, ErrSetupNeeded
	}
	parts := strings.Split(flow, ".")
	if len(parts) != 3 || slices.Contains(parts, "") || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(state)) != 1 {
		return "", Person{}, nil, errStateDiffer
	}
	provider, cfg, err := id.oidc.config(ctx)
	if err != nil {
		return "", Person{}, nil, err
	}
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(parts[2]))
	if err != nil {
		return "", Person{}, nil, fmt.Errorf("OIDC code exchange: %w", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	idt, err := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}).Verify(ctx, raw)
	if err != nil {
		return "", Person{}, nil, fmt.Errorf("OIDC ID token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(parts[1])) != 1 {
		return "", Person{}, nil, errors.New("OIDC nonce does not match")
	}
	if idt.Subject == "" {
		return "", Person{}, nil, ErrNoClaims
	}
	var claims struct {
		Email         string   `json:"email"`
		EmailVerified bool     `json:"email_verified"`
		Groups        []string `json:"groups"`
	}
	if err := idt.Claims(&claims); err != nil {
		return "", Person{}, nil, fmt.Errorf("OIDC claims: %w", err)
	}
	iss, sub := sql.NullString{String: idt.Issuer, Valid: true}, sql.NullString{String: idt.Subject, Valid: true}
	c := id.oidc.cfg
	in := func(g string) bool { return g != "" && slices.Contains(claims.Groups, g) }
	admin := in(c.AdminGroup)
	// login signs p in; email is the verified email when this sign-in may link p anew, and NULL when it found its
	// subject linked, so it succeeds only while that link still holds.
	login := func(p Person, email sql.NullString) (Person, error) {
		var now Person
		err := id.pool.Write(ctx, func(q *db.Queries) (err error) {
			if now, err = q.OIDCSignIn(ctx, db.OIDCSignInParams{ID: p.ID, Issuer: iss, Subject: sub, Email: email, Now: db.At(id.now())}); err != nil {
				return err
			}
			// Linked anew, the account is this identity's alone: what was opened or made with the password before it ends too.
			if email.Valid && !now.KeepsPassword {
				if err := errors.Join(q.DeletePersonSessions(ctx, now.ID), q.DeletePersonKeys(ctx, now.ID)); err != nil {
					return err
				}
			}
			// The group grants Admin, and takes away only the Admin it gave.
			is, from := admin || now.IsAdmin && !now.AdminFromOidc, admin && (now.AdminFromOidc || !now.IsAdmin)
			if is != now.IsAdmin || from != now.AdminFromOidc {
				if err := q.KeepStaffSittings(ctx, now.ID); err != nil {
					return err
				}
				now, err = q.SetGroupAdmin(ctx, db.SetGroupAdminParams{ID: now.ID, IsAdmin: is, FromOidc: from})
			}
			return err
		})
		if errors.Is(err, sql.ErrNoRows) {
			if p.Disabled {
				return Person{}, ErrDisabled
			}
			return Person{}, ErrNotLinked
		}
		return now, err
	}
	// The subject names the person; the email may since belong to someone else, or have changed.
	before, err := id.q.GetPersonByOIDC(ctx, db.GetPersonByOIDCParams{Issuer: iss, Subject: sub})
	if err == nil {
		was = &before
		if p, err = login(before, sql.NullString{}); err != nil {
			return "", Person{}, nil, err
		}
		token, p, err = id.session(ctx, p)
		return token, p, was, err
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", Person{}, nil, err
	}
	// Not linked yet: the email finds the account, so it must be one the provider verified.
	email, err := cleanEmail(claims.Email)
	if err != nil {
		return "", Person{}, nil, ErrNoClaims
	}
	// Only email_verified says the person controls the address (OIDC Core 5.1); a claim that its domain belongs to
	// the organization does not.
	if !claims.EmailVerified {
		return "", Person{}, nil, ErrUnverified
	}
	before, err = id.q.GetPersonByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		if !in(c.AllowedGroup) && (c.AllowedDomain == "" || !strings.HasSuffix(email, "@"+c.AllowedDomain)) {
			return "", Person{}, nil, ErrNotAllowed
		}
		p, err = id.q.CreateOIDCPerson(ctx, db.CreateOIDCPersonParams{Email: email, InAdminGroup: admin, Issuer: iss, Subject: sub, Now: db.At(id.now())})
		if errors.Is(err, sql.ErrNoRows) {
			return "", Person{}, nil, errors.New("OIDC: the email was taken during the sign-in")
		}
	} else if err == nil {
		was = &before
		p, err = login(before, sql.NullString{String: email, Valid: true})
	}
	if err != nil {
		return "", Person{}, nil, err
	}
	token, p, err = id.session(ctx, p)
	return token, p, was, err
}
