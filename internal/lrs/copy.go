package lrs

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/source"
)

// ErrBadCopy is settings of the copy Guildhall does not take.
var ErrBadCopy = errors.New("the other LRS needs an https address without a user, query or fragment, a key and its secret; a new address or key needs the secret again")

const (
	copyTimeout = 15 * time.Second
	copyBatch   = 100
	maxWait     = time.Hour
)

// copier sends each statement queued with its commit (AddStatement) to the other record store, one at a time, in
// order. Nothing waits for it: a grade commits with a row in the queue, whatever the other store does.
type copier struct {
	mu     sync.Mutex                         // one round, or one change of the settings, at a time
	halt   atomic.Pointer[context.CancelFunc] // ends the round under way
	seal   cipher.AEAD
	client *http.Client
	log    *slog.Logger
}

// New is the LRS of pool's database. key is what the copy's secret is sealed under; roots is whom the other store's
// certificate is checked by, nil for the system's; dial connects to it, nil for anywhere source.Dialer allows, a private
// network too, as an Admin named the address.
func New(pool *db.DB, key []byte, roots *x509.CertPool, dial Dial, log *slog.Logger) *LRS {
	k := sha256.Sum256(append([]byte("guildhall lrs copy\x00"), key...))
	block, _ := aes.NewCipher(k[:]) // 32 bytes is a key
	seal, _ := cipher.NewGCM(block)
	l := &LRS{pool: pool}
	l.copy.seal, l.copy.log = seal, log
	l.copy.client = copyClient(roots, dial, http.ProxyFromEnvironment)
	return l
}

func copyClient(roots *x509.CertPool, dial Dial, proxy func(*http.Request) (*url.URL, error)) *http.Client {
	if dial == nil {
		dial = source.Dialer(true).DialContext
		// A proxy the operator set may be on this machine: its own address is open, and no other here.
		if u, err := proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: "lrs.invalid"}}); err == nil && u != nil {
			guarded, own := dial, net.JoinHostPort(u.Hostname(), cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[u.Scheme], "1080"))
			dial = func(ctx context.Context, network, address string) (net.Conn, error) {
				if address == own {
					return new(net.Dialer).DialContext(ctx, network, address)
				}
				return guarded(ctx, network, address)
			}
		}
	}
	c, tr := Guarded(dial)
	tr.TLSClientConfig, tr.Proxy, c.Timeout = &tls.Config{RootCAs: roots}, proxy, copyTimeout
	return c
}

// Copy is the copy's settings and how it goes, without its secret.
func (l *LRS) Copy(ctx context.Context) (api.LRSCopy, error) {
	c, err := db.New(l.pool).GetCopy(ctx, db.At(time.Now()))
	out := api.LRSCopy{Enabled: c.Enabled, URL: c.Url, Key: c.Key, HasSecret: c.Secret != nil, Waiting: int(c.Waiting), Refused: int(c.Refused), Problem: c.Problem}
	if c.SentAt.Valid {
		out.Sent = &c.SentAt.Time
	}
	return out, err
}

// SetCopy keeps the settings. An empty secret keeps the one there, for the same address and key only, so it never
// goes to another store. What still waits goes on while the copy stays on with the same address, or with another when
// KeepWaiting says so; else it is dropped.
func (l *LRS) SetCopy(ctx context.Context, s api.LRSCopy) error {
	if halt := l.copy.halt.Load(); halt != nil {
		(*halt)()
	}
	l.copy.mu.Lock()
	defer l.copy.mu.Unlock()
	s.URL = strings.TrimRight(strings.TrimSpace(s.URL), "/")
	return l.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		was, err := q.GetCopy(ctx, db.At(time.Now()))
		if err != nil {
			return err
		}
		p := db.SetCopyParams{Now: db.At(time.Now()), Enabled: s.Enabled, Url: s.URL, Key: s.Key, Secret: was.Secret}
		if same := s.URL == was.Url && s.Key == was.Key; s.Secret != "" {
			p.Secret = l.copy.sealed(s.Secret)
		} else if !same {
			p.Secret = nil
		}
		u, err := url.Parse(s.URL)
		if s.URL != "" && (err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "") ||
			len(s.URL) > 2000 || len(s.Key)+len(s.Secret) > 2000 || strings.ContainsAny(s.Key, ":\x00\r\n") ||
			s.Enabled && (s.URL == "" || s.Key == "" || p.Secret == nil) {
			return ErrBadCopy
		}
		if !s.Enabled || !was.Enabled || s.URL != was.Url && !s.KeepWaiting {
			if err := q.DropCopyQueue(ctx); err != nil {
				return err
			}
		}
		return q.SetCopy(ctx, p)
	})
}

func (c *copier) sealed(secret string) []byte {
	nonce := make([]byte, c.seal.NonceSize())
	rand.Read(nonce)
	return c.seal.Seal(nonce, nonce, []byte(secret), nil)
}

func (c *copier) opened(b []byte) (string, error) {
	n := c.seal.NonceSize()
	if len(b) < n {
		return "", errors.New("no secret")
	}
	s, err := c.seal.Open(nil, b[:n], b[n:], nil)
	return string(s), err
}

// Run sends what is queued, looking every so often, until ctx ends. What a stop cuts short stays queued.
func (l *LRS) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := jobs.Safely(ctx, l.round); err != nil && !errors.Is(err, context.Canceled) {
			l.copy.log.Error("copy to the other LRS", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// round sends up to copyBatch statements, unless the copy is off or waits after a failure.
func (l *LRS) round(ctx context.Context) error {
	l.copy.mu.Lock()
	defer l.copy.mu.Unlock()
	ctx, halt := context.WithCancel(ctx)
	defer halt()
	l.copy.halt.Store(&halt)
	q := db.New(l.pool)
	c, err := q.GetCopy(ctx, db.At(time.Now()))
	if err != nil || !c.Due || c.Waiting == 0 {
		return err
	}
	fail := func(problem string) error {
		wait := min(5*time.Second<<min(c.Failures, 20), maxWait)
		l.copy.log.Warn("copy to the other LRS failed", "problem", problem, "again_in", wait.String())
		return q.CopyFailed(ctx, db.CopyFailedParams{Problem: problem, TryAt: db.At(time.Now().Add(wait))})
	}
	secret, err := l.copy.opened(c.Secret)
	if err != nil {
		return fail("Guildhall cannot read the kept secret, as its own key changed: enter it again")
	}
	rows, err := q.CopyDue(ctx, copyBatch)
	if err != nil {
		return err
	}
	for _, s := range rows {
		files, err := Statements{Pool: l.pool}.Files(ctx, []string{s.ID})
		if err != nil {
			return err
		}
		status, err := l.copy.put(ctx, c.Url, c.Key, secret, s.ID, s.Body, files)
		switch {
		case ctx.Err() != nil:
			return nil
		case err != nil:
			return fail("it did not answer, or not over a connection Guildhall trusts")
		case status == http.StatusOK || status == http.StatusNoContent:
			if err := l.pool.Write(ctx, func(q *db.Queries) error {
				if err := q.CopySent(ctx, s.ID); err != nil {
					return err
				}
				return q.CopyWorks(ctx)
			}); err != nil {
				return err
			}
		case status == http.StatusBadRequest, status == http.StatusConflict, status == http.StatusRequestEntityTooLarge, status == http.StatusUnprocessableEntity:
			// About this statement alone: it is set aside, and holds up none after it.
			l.copy.log.Warn("the other LRS refused a statement", "statement", s.ID, "status", status)
			if err := q.CopyRefused(ctx, db.CopyRefusedParams{StatementID: s.ID, Refused: fmt.Sprint(status)}); err != nil {
				return err
			}
		default:
			return fail(fmt.Sprintf("it answered %d", status))
		}
	}
	return nil
}

// put sends one statement and returns the status answered. An authority and a stored time are the other store's to say.
func (c *copier) put(ctx context.Context, base, key, secret, id, body string, files []cmi5.File) (int, error) {
	var st map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		return 0, err
	}
	delete(st, "authority")
	delete(st, "stored")
	b, err := json.Marshal(st)
	if err != nil {
		return 0, err
	}
	ct := "application/json"
	if len(files) > 0 {
		if b, ct, err = cmi5.Multipart(b, files); err != nil {
			return 0, err
		}
	}
	status, _, err := Do(ctx, c.client, "PUT", base+"/statements?statementId="+url.QueryEscape(id),
		"Basic "+base64.StdEncoding.EncodeToString([]byte(key+":"+secret)), ct, b, 64<<10)
	if status != 0 {
		return status, nil
	}
	return 0, err
}
