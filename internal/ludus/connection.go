package ludus

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// How the Ludus certificate is checked.
const (
	TrustConfirmed   = "confirmed"   // a public CA vouches for it, or an Admin confirmed its fingerprint
	TrustCAFile      = "ca-file"     // LUDUS_CA_FILE
	TrustFingerprint = "fingerprint" // LUDUS_TLS_FINGERPRINT
)

// maxAnswer bounds what Guildhall reads of one Ludus answer.
const maxAnswer = 64 << 20

var (
	ErrNotConnected    = errors.New("Guildhall is not connected to Ludus yet: an Admin enters its URL and API key on the Admin page Ludus")
	ErrKeyUnreadable   = errors.New("the stored Ludus API key cannot be read: it was entered for another address, or with another key file. An Admin enters it again on the Admin page Ludus")
	ErrCertUnconfirmed = errors.New("the Ludus certificate is not confirmed yet: an Admin compares its fingerprint on the Admin page Ludus, and until then Guildhall sends no key")
	ErrCertChanged     = errors.New("the Ludus certificate changed: Guildhall stopped calling Ludus until an Admin trusts the new one")
	ErrCertWrong       = errors.New("the Ludus certificate does not match LUDUS_TLS_FINGERPRINT")
	ErrNothingToTrust  = errors.New("there is no new Ludus certificate to trust, or it changed again; reload and check it")
	ErrNotConfirmed    = errors.New("this is not the certificate you confirmed: check the server again and compare the fingerprint it shows now")
	// ErrMoving is a call while Guildhall leaves one Ludus server for another: what asked may still go by the old one's IDs.
	ErrMoving  = errors.New("Guildhall is moving to another Ludus server and first lets the work it began end; try again in a moment")
	ErrFromEnv = errors.New("this is set in Guildhall's environment, which wins over the page: change it there and restart Guildhall")
	// ErrFenced is a Ludus call from a fenced clone: never sent.
	ErrFenced = errors.New("this Guildhall is a fenced clone, so it calls no Ludus")
)

// Unready reports whether err is that Guildhall may not call Ludus at all until an Admin acts, which err says.
func Unready(err error) bool {
	var other *OtherServerError
	return errors.Is(err, ErrNotConnected) || errors.Is(err, ErrKeyUnreadable) || errors.Is(err, ErrCertUnconfirmed) || errors.Is(err, ErrCertChanged) || errors.Is(err, ErrMoving) || errors.As(err, &other)
}

// SetupError is why Guildhall did not take a Ludus server, with what to do about it, for the Admin.
type SetupError string

func (e SetupError) Error() string { return string(e) }

// OtherServerError refuses another Ludus server than the one Guildhall's Ranges are on: there it would find none of them,
// take them for destroyed, and leave them running where they are.
type OtherServerError struct {
	URL              string // where that one was last found
	Ranges, Attempts int64  // Guildhall's Ranges there, and the Submits on them that wait for a grade
	// Only Connect looks there. Answers: another Ludus server than the one being connected answers. Here: the one being
	// connected does. Neither: none answered just now, which does not say that it is gone.
	Answers, Here bool
}

func (e *OtherServerError) Error() string {
	return fmt.Sprintf("this is another Ludus server than the one Guildhall's Ranges are on (%d there): point Guildhall back at that one, or destroy them there first. If it is gone for good, an Admin says so on the Admin page Ludus", e.Ranges)
}

// Leave is an Admin's word that the server Guildhall's Ranges are on is gone for good, so that it gives them up.
type Leave struct {
	Anyway bool // also while a Ludus server still answers at the old address
	// Answers is set by Connect, for Record: one did.
	Answers bool
	// Record keeps what was given up, in the transaction that drops the Ranges.
	Record func(ctx context.Context, q *db.Queries, lost []db.Range) error
}

// Config is what Guildhall's environment says of Ludus. What it leaves empty an Admin enters on the page.
type Config struct {
	URL         string        // LUDUS_URL, such as https://ludus.example.internal:8080
	APIKey      string        // LUDUS_API_KEY
	CAFile      string        // LUDUS_CA_FILE
	Fingerprint string        // LUDUS_TLS_FINGERPRINT, SHA-256 of the certificate, hex with or without colons
	Endpoint    string        // LUDUS_WIREGUARD_ENDPOINT, host:port, in place of the one in the config Ludus makes
	Secret      []byte        // encrypts the stored key
	Timeout     time.Duration // the limit on each call; 30 seconds when zero
	// Fenced is GUILDHALL_FENCED: a restored copy, from which no call leaves for Ludus. Every call fails with ErrFenced
	// before it is sent.
	Fenced bool
}

// fence is the transport of a fenced client: it sends nothing.
type fence struct{}

func (fence) RoundTrip(*http.Request) (*http.Response, error) { return nil, ErrFenced }

// Client calls the one Ludus server Guildhall manages. Its URL and key may be changed while it runs: a call under way
// ends on the old connection, and the next one uses the new.
type Client struct {
	cfg     Config
	bare    bool   // asks on link as it is, whichever server that turns out to be
	pool    *db.DB // nil in guildhall check, which keeps nothing
	log     *slog.Logger
	changed chan struct{}

	changing sync.Mutex   // one change of the settings at a time
	moving   atomic.Bool  // between two servers: no call goes to either
	moves    atomic.Int64 // counts the servers left (Pin)
	mu       sync.Mutex   // guards what is below; never held while a link's own is taken
	url      string
	endpoint string
	keyErr   error // why the stored key is not used
	link     *link // nil while the URL or the key is missing

	reading sync.Map // Range ID to a chan struct{} that who reads the Range holds (GetRange)
	records sync.Map // Ludus user ID to the *record of whose turn it is to save the user
	of      *Client  // whose records a bare client shares
}

// link is the connection to one URL with one key.
type link struct {
	url, key  string
	host      string // checked against public certificates
	mode, pin string // pin is TrustFingerprint's
	http      *http.Client
	console   *httputil.ReverseProxy
	log       *slog.Logger
	settled   atomic.Bool                      // this is the server Guildhall's Ranges are on
	other     atomic.Pointer[OtherServerError] // the last look found another one
	save      func(trusted, seen string) error // keeps the certificate across restarts; nil keeps it in memory

	mu      sync.Mutex
	trusted string // the last accepted fingerprint
	seen    string // the last one presented
}

// New is the client the environment and, for what that leaves empty, the database describe. pool may be nil: then the
// environment has to say everything, the certificate too.
func New(ctx context.Context, cfg Config, pool *db.DB, log *slog.Logger) (*Client, error) {
	c := &Client{cfg: cfg, pool: pool, log: log, changed: make(chan struct{}, 1)}
	if cfg.URL != "" || pool == nil {
		var err error
		if c.cfg.URL, err = parseURL(cfg.URL); err != nil {
			return nil, fmt.Errorf("LUDUS_URL: %w", err)
		}
	}
	if cfg.Endpoint != "" && !hostPort(cfg.Endpoint) {
		return nil, errors.New("LUDUS_WIREGUARD_ENDPOINT must be host:port, such as ludus.example.com:51820")
	}
	switch {
	case cfg.CAFile != "" && cfg.Fingerprint != "":
		return nil, errors.New("set LUDUS_CA_FILE or LUDUS_TLS_FINGERPRINT, not both")
	case pool == nil && cfg.CAFile == "" && cfg.Fingerprint == "":
		return nil, errors.New("set LUDUS_TLS_FINGERPRINT or LUDUS_CA_FILE to say which certificate Ludus has")
	}
	if _, err := c.newLink("https://ludus.invalid", ""); err != nil { // the certificate settings, whatever the URL is
		return nil, err
	}
	var row db.LudusConnection
	if pool != nil {
		var err error
		if row, err = db.New(pool).GetLudusConnection(ctx); err != nil {
			return nil, err
		}
	}
	return c, c.load(row)
}

// load takes up the settings: the environment's, else the row's.
func (c *Client) load(row db.LudusConnection) error {
	address, key := cmp.Or(c.cfg.URL, row.Url), c.cfg.APIKey
	var keyErr error
	if key == "" && len(row.ApiKey) > 0 {
		// Bound to the URL it was entered for, so it never goes to another one, whoever changed that.
		if key = Unseal(c.cfg.Secret, row.ApiKey, address); key == "" {
			keyErr = ErrKeyUnreadable
		}
	}
	var l *link
	if address != "" && key != "" {
		var err error
		if l, err = c.newLink(address, key); err != nil {
			return err
		}
		// A stop from before is not taken up: row.Seen may be another address's certificate. The first handshake looks
		// again, before the key is sent.
		l.trusted, l.seen = row.Trusted, row.Trusted
		l.settled.Store(c.pool == nil || row.Server != "" && row.ServerUrl == address)
		if c.pool != nil {
			l.save = c.saver(l)
		}
	}
	c.mu.Lock()
	old := c.link
	c.url, c.endpoint, c.keyErr, c.link = address, cmp.Or(c.cfg.Endpoint, row.Endpoint), keyErr, l
	c.mu.Unlock()
	if old != nil {
		old.http.CloseIdleConnections()
	}
	return nil
}

// Changed says that the URL, the key, the certificate or the endpoint changed, for the one reader that acts on it.
func (c *Client) Changed() <-chan struct{} { return c.changed }

func (c *Client) notify() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

func parseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", SetupError("The Ludus URL must be an https:// address such as https://ludus.example.internal:8080.")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func hostPort(s string) bool {
	host, port, err := net.SplitHostPort(s)
	n, perr := strconv.Atoi(port)
	return err == nil && perr == nil && n > 0 && n < 65536 && host != "" && !strings.ContainsAny(host, " \t\r\n=/")
}

func (c *Client) newLink(address, key string) (*link, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	l := &link{url: address, host: u.Hostname(), key: key, mode: TrustConfirmed, log: c.log}
	tc := &tls.Config{MinVersion: tls.VersionTLS12, VerifyConnection: l.verify}
	switch {
	case c.cfg.CAFile != "":
		pem, err := os.ReadFile(c.cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("LUDUS_CA_FILE: %w", err)
		}
		tc.RootCAs = x509.NewCertPool()
		if !tc.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("LUDUS_CA_FILE holds no PEM certificate")
		}
		l.mode = TrustCAFile
	case c.cfg.Fingerprint != "":
		if l.pin = bareHex(c.cfg.Fingerprint); len(l.pin) != 64 {
			return nil, errors.New("LUDUS_TLS_FINGERPRINT must be a SHA-256 fingerprint (64 hex digits)")
		}
		l.mode = TrustFingerprint
	}
	// Not skip-verify: except with a CA file, Go's chain check is replaced by l.verify, which runs on every handshake.
	tc.InsecureSkipVerify = l.mode != TrustCAFile
	l.http = c.httpClient(tc)
	view, _ := url.Parse(address + "/api/v2/vm/console/view") // u parsed, so this does too
	l.console = &httputil.ReverseProxy{Transport: l.http.Transport, Rewrite: func(pr *httputil.ProxyRequest) {
		out := *view
		out.RawQuery = url.Values{"ticket": {pr.In.URL.Query().Get("ticket")}}.Encode()
		pr.Out.URL = &out
		pr.Out.Host = ""
		pr.Out.Header.Del("Cookie") // Guildhall's session never reaches Ludus
		pr.Out.Header.Del("X-API-KEY")
	}}
	return l, nil
}

func (c *Client) httpClient(tc *tls.Config) *http.Client {
	var transport http.RoundTripper = &http.Transport{TLSClientConfig: tc, Proxy: http.ProxyFromEnvironment}
	if c.cfg.Fenced {
		transport = fence{}
	}
	return &http.Client{
		Timeout:   cmp.Or(c.cfg.Timeout, 30*time.Second),
		Transport: transport,
		// Never follow redirects: Go would resend X-API-KEY to the new host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// public reports whether a public CA vouches for the certificate and it names host. An IP address counts as a name:
// Go leaves cs.ServerName empty for one, and an empty name would let any public certificate through.
func public(certs []*x509.Certificate, host string) bool {
	inter := x509.NewCertPool()
	for _, ic := range certs[1:] {
		inter.AddCert(ic)
	}
	_, err := certs[0].Verify(x509.VerifyOptions{DNSName: host, Intermediates: inter})
	return err == nil
}

// user is whose the key is: Ludus puts the user ID and a dot in front of each. "" for a key without one.
func (l *link) user() string {
	if u, _, ok := strings.Cut(l.key, "."); ok {
		return u
	}
	return ""
}

// verify runs on every TLS handshake, before any request (and so the key) is sent.
func (l *link) verify(cs tls.ConnectionState) error {
	fp := Fingerprint(cs.PeerCertificates[0])
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.halt(); err != nil {
		return err // a handshake already in flight must not clear the stop
	}
	before := [2]string{l.trusted, l.seen}
	l.seen = fp
	switch {
	case l.mode == TrustCAFile: // the chain was already verified against LUDUS_CA_FILE
		l.trusted = fp
		return nil
	case l.mode == TrustFingerprint && bareHex(fp) != l.pin:
		return ErrCertWrong
	case l.mode == TrustFingerprint:
		l.trusted = fp
		return nil
	case fp != l.trusted && !public(cs.PeerCertificates, l.host):
		l.log.Warn("the Ludus certificate is not the confirmed one; Guildhall calls Ludus only after an Admin confirms it", "confirmed", l.trusted, "seen", fp)
		l.keep(before) // stopped in memory even if this save fails
		return l.halt()
	}
	l.trusted = fp
	if err := l.keep(before); err != nil {
		l.trusted, l.seen = before[0], before[1]
		return err
	}
	return nil
}

// keep saves the certificate when it changed. Caller holds l.mu.
func (l *link) keep(before [2]string) error {
	if l.save == nil || before == [2]string{l.trusted, l.seen} {
		return nil
	}
	err := l.save(l.trusted, l.seen)
	if err != nil {
		l.log.Error("save the Ludus certificate", "err", err)
	}
	return err
}

// saver saves l's certificate for as long as l is the link in use.
func (c *Client) saver(l *link) func(trusted, seen string) error {
	return func(trusted, seen string) error {
		c.mu.Lock()
		now := c.link == l
		c.mu.Unlock()
		if !now {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return db.New(c.pool).SaveLudusCertificate(ctx, db.SaveLudusCertificateParams{Trusted: trusted, Seen: seen})
	}
}

// halt is why no call is made: the certificate seen is not the confirmed one. Caller holds l.mu.
func (l *link) halt() error {
	switch {
	case l.mode != TrustConfirmed || l.seen == l.trusted:
		return nil
	case l.trusted == "":
		return ErrCertUnconfirmed
	}
	return ErrCertChanged
}

// Certificate returns the trusted and the last seen fingerprints, and whether calls are stopped until an Admin
// confirms the one seen: it changed, or none was confirmed yet (trusted is empty).
func (c *Client) Certificate() (trusted, seen string, stopped bool) {
	l := c.current()
	if l == nil {
		return "", "", false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.trusted, l.seen, l.halt() != nil
}

// Trust accepts the certificate seen. fingerprint must be the one the Admin was shown.
func (c *Client) Trust(ctx context.Context, fingerprint string) error {
	l := c.current()
	if l == nil {
		return ErrNothingToTrust
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.halt() == nil || bareHex(fingerprint) != bareHex(l.seen) {
		return ErrNothingToTrust
	}
	if err := db.New(c.pool).SaveLudusCertificate(ctx, db.SaveLudusCertificateParams{Trusted: l.seen, Seen: l.seen}); err != nil {
		return err
	}
	l.trusted = l.seen
	l.settled.Store(false) // it may be another server
	c.notify()
	return nil
}

func (c *Client) current() *link {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.link
}

// Settings is the connection as the Admin page Ludus shows it: everything but the key.
type Settings struct {
	URL, Endpoint               string // Endpoint is "" while the one Ludus names is used
	TrustMode                   string
	KeyPresent                  bool
	User                        string // whose the key is, by the part before its dot; "" for a key without one
	URLEnv, KeyEnv, EndpointEnv bool   // set in the environment, which wins
	Err                         error  // why no call is made at all, before asking anyone
}

func (c *Client) Settings() Settings {
	c.mu.Lock()
	s := Settings{URL: c.url, Endpoint: c.endpoint, KeyPresent: c.link != nil || c.cfg.APIKey != "", Err: c.keyErr, TrustMode: TrustConfirmed,
		URLEnv: c.cfg.URL != "", KeyEnv: c.cfg.APIKey != "", EndpointEnv: c.cfg.Endpoint != ""}
	l := c.link
	c.mu.Unlock()
	if l != nil {
		s.User = l.user()
	}
	switch {
	case c.cfg.CAFile != "":
		s.TrustMode = TrustCAFile
	case c.cfg.Fingerprint != "":
		s.TrustMode = TrustFingerprint
	}
	if l == nil {
		s.Err = cmp.Or(s.Err, ErrNotConnected)
	} else {
		l.mu.Lock()
		s.Err = l.halt()
		l.mu.Unlock()
		if other := l.other.Load(); s.Err == nil && c.moving.Load() {
			s.Err = ErrMoving
		} else if s.Err == nil && other != nil {
			s.Err = other
		}
	}
	return s
}

// URL is the Ludus server's address; empty before setup.
func (c *Client) URL() string { return c.Settings().URL }

// Endpoint is the WireGuard address to use in place of the one in the config Ludus makes; empty uses that one.
func (c *Client) Endpoint() string { return c.Settings().Endpoint }

// SetEndpoint keeps the WireGuard address, host:port; empty goes back to the one Ludus names.
func (c *Client) SetEndpoint(ctx context.Context, endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	switch {
	case c.cfg.Endpoint != "":
		return ErrFromEnv
	case endpoint != "" && !hostPort(endpoint):
		return SetupError("The WireGuard address must be host:port, such as ludus.example.com:51820.")
	}
	if err := db.New(c.pool).SetLudusEndpoint(ctx, endpoint); err != nil {
		return err
	}
	c.mu.Lock()
	c.endpoint = endpoint
	c.mu.Unlock()
	c.notify()
	return nil
}

// Seen is a server's certificate, read before any key is sent to it.
type Seen struct {
	URL, Fingerprint, Issuer string
	Names                    []string
	Expires                  time.Time
	Public                   bool // a public CA vouches for it
	Known                    bool // the one confirmed for this URL already
}

// Look asks the server at raw who it is, without a key: whether it answers, is a Ludus server, and which certificate
// it has.
func (c *Client) Look(ctx context.Context, raw string) (Seen, error) {
	address, err := c.address(raw)
	if err != nil {
		return Seen{}, err
	}
	return c.look(ctx, address)
}

func (c *Client) look(ctx context.Context, address string) (Seen, error) {
	hc := c.httpClient(&tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}) // nothing secret is sent
	defer hc.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/api/v2/", nil)
	if err != nil {
		return Seen{}, err
	}
	res, err := hc.Do(req)
	if errors.Is(err, ErrFenced) {
		return Seen{}, ErrFenced
	} else if err != nil {
		return Seen{}, unreachable(address, err)
	}
	defer res.Body.Close()
	// Ludus answers a call without a key with 401 and its reason in JSON.
	var e struct{ Error string }
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&e); res.StatusCode != http.StatusUnauthorized || e.Error == "" || res.TLS == nil {
		return Seen{}, SetupError(fmt.Sprintf("Something answers at %s, but it is not the Ludus API (it answered %d). Check the host and the port: Ludus listens on 8080.", address, res.StatusCode))
	}
	leaf := res.TLS.PeerCertificates[0]
	u, _ := url.Parse(address)
	s := Seen{URL: address, Fingerprint: Fingerprint(leaf), Issuer: leaf.Issuer.String(), Names: leaf.DNSNames, Expires: leaf.NotAfter,
		Public: public(res.TLS.PeerCertificates, u.Hostname())}
	for _, ip := range leaf.IPAddresses {
		s.Names = append(s.Names, ip.String())
	}
	trusted, _, _ := c.Certificate()
	s.Known = c.URL() == address && trusted == s.Fingerprint
	return s, nil
}

// address is the URL to connect to: the environment's, which the page may repeat but not change.
func (c *Client) address(raw string) (string, error) {
	if c.cfg.URL != "" && strings.TrimSpace(raw) == "" {
		return c.cfg.URL, nil
	}
	address, err := parseURL(raw)
	if err == nil && c.cfg.URL != "" && address != c.cfg.URL {
		err = ErrFromEnv
	}
	return address, err
}

func unreachable(address string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return SetupError(fmt.Sprintf("No answer from %s (%s). Check the address and the port, that Ludus runs, and that a firewall lets Guildhall's machine reach it.", address, err))
}

const addAdmin = "ludus users add --name guildhall --userid guildhall --email guildhall@example.com --admin"

// Connect takes up the Ludus server at raw with key, once every check passed: the certificate is the one the Admin
// confirmed, the version is one Guildhall supports, the key is an admin's, and it is the server Guildhall's Ranges are on.
// Until then Guildhall keeps what it had. Another server than that is an OtherServerError, unless leave says the old one is
// gone. It returns the Ludus user the key belongs to.
func (c *Client) Connect(ctx context.Context, raw, key, fingerprint string, leave *Leave) (User, error) {
	c.changing.Lock()
	defer c.changing.Unlock()
	if key = strings.TrimSpace(key); c.cfg.APIKey != "" {
		if key != "" && key != c.cfg.APIKey {
			return User{}, ErrFromEnv
		}
		key = c.cfg.APIKey
	}
	if key == "" || strings.ContainsAny(key, " \t\r\n") {
		return User{}, SetupError("Enter the API key of a Ludus admin user, one line without spaces.")
	}
	seen, err := c.Look(ctx, raw)
	if err != nil {
		return User{}, err
	}
	if bareHex(fingerprint) != bareHex(seen.Fingerprint) {
		return User{}, ErrNotConfirmed
	}
	l, err := c.newLink(seen.URL, key)
	if err != nil {
		return User{}, err
	}
	l.trusted, l.seen = seen.Fingerprint, seen.Fingerprint
	defer l.http.CloseIdleConnections()
	user, server, err := c.on(l).check(ctx)
	if err != nil {
		return User{}, err
	}
	if old, err := c.old(ctx, server); err != nil {
		return User{}, err
	} else if old != nil && old.Ranges > 0 {
		if old.Here = old.URL == seen.URL; !old.Here {
			was, err := c.look(ctx, old.URL)
			old.Answers = err == nil && was.Fingerprint != seen.Fingerprint
			old.Here = err == nil && !old.Answers
		}
		if leave == nil || old.Answers && !leave.Anyway {
			return User{}, old
		}
		leave.Answers = old.Answers
	}
	var sealed []byte
	if c.cfg.APIKey == "" {
		if sealed, err = Seal(c.cfg.Secret, key, seen.URL); err != nil {
			return User{}, err
		}
	}
	var row db.LudusConnection
	err = c.adopt(ctx, server, seen.URL, leave, func(q *db.Queries) error {
		row, err = q.SaveLudusConnection(ctx, db.SaveLudusConnectionParams{Url: seen.URL, ApiKey: sealed, Trusted: seen.Fingerprint})
		return err
	}, func() error { return c.load(row) })
	if err != nil {
		return User{}, err
	}
	c.notify()
	return user, nil
}

// on is a client that asks on l as it is, whichever server that turns out to be.
func (c *Client) on(l *link) *Client { return &Client{link: l, bare: true, log: c.log, of: c} }

// check asks the server whether Guildhall can work with it and this key.
func (c *Client) check(ctx context.Context) (User, string, error) {
	version, err := c.Version(ctx)
	var refused *StatusError
	switch {
	case errors.As(err, &refused) && strings.Contains(refused.Message, "ROOT key"):
		return User{}, "", SetupError("This is the ROOT key of the Ludus host, which works for user actions only. Make an admin user for Guildhall on the Ludus host and enter its key: " + addAdmin)
	case errors.As(err, &refused) && (refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden):
		return User{}, "", SetupError("Ludus refused the key (" + refused.Message + "). Enter the whole key, with the user ID and the dot in front, or make a new one on the Ludus host: ludus users apikey --user guildhall")
	case errors.As(err, &refused):
		return User{}, "", SetupError(fmt.Sprintf("Ludus answered %d to its version check (%s). See the log of the Ludus server.", refused.Status, refused.Message))
	case errors.Is(err, ErrCertWrong):
		return User{}, "", SetupError("The certificate does not match LUDUS_TLS_FINGERPRINT in Guildhall's environment. Correct it there, or remove it, and restart Guildhall.")
	case errors.As(err, new(*tls.CertificateVerificationError)):
		return User{}, "", SetupError("The certificate does not pass LUDUS_CA_FILE in Guildhall's environment (" + err.Error() + "). Correct it there, or remove it, and restart Guildhall.")
	case err != nil:
		return User{}, "", unreachable(c.link.url, err)
	case Older(version):
		return User{}, "", SetupError("This server runs Ludus " + version + ", and Guildhall needs " + MinVersion + " or newer. Upgrade Ludus, then connect again.")
	}
	user, server, err := c.identify(ctx)
	switch {
	case err != nil:
		return User{}, "", SetupError("Ludus did not say whose key this is, or gave no WireGuard config for it (" + err.Error() + "). See the log of the Ludus server.")
	case !user.IsAdmin:
		return User{}, "", SetupError("The key belongs to the Ludus user " + user.UserID + ", which is not an admin, so Guildhall could not make users and Ranges with it. Enter the key of an admin user. To make one on the Ludus host: " + addAdmin)
	}
	return user, server, nil
}

// identify asks whose key this is, and for the server's WireGuard public key, by which Guildhall knows the server again
// whatever its address or certificate is.
func (c *Client) identify(ctx context.Context) (User, string, error) {
	user, err := c.Self(ctx)
	if err != nil {
		return user, "", err
	}
	conf, err := c.WireGuard(ctx, user.UserID)
	if err != nil {
		return user, "", err
	}
	for line := range strings.Lines(conf) {
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "PublicKey" {
			return user, strings.TrimSpace(v), nil
		}
	}
	return user, "", errors.New("the WireGuard config names no PublicKey")
}

// old is what Guildhall has on the server it worked with, when that is another than server; nil when it is the same, or
// Guildhall had none.
func (c *Client) old(ctx context.Context, server string) (*OtherServerError, error) {
	q := db.New(c.pool)
	was, err := q.GetLudusConnection(ctx)
	if err != nil || was.Server == "" || was.Server == server {
		return nil, err
	}
	n, err := q.CountInLudus(ctx)
	return &OtherServerError{URL: was.ServerUrl, Ranges: n.Ranges, Attempts: n.Attempts}, err
}

// adopt records that Guildhall's work is on server, at address, with also in the same transaction, and then runs open,
// which lets calls through to it. Another server than before is refused while Guildhall has Ranges on that one and leave
// does not give them up; else what Guildhall knew of that one is forgotten (move).
func (c *Client) adopt(ctx context.Context, server, address string, leave *Leave, also func(*db.Queries) error, open func() error) error {
	old, err := c.old(ctx, server)
	switch {
	case err != nil:
		return err
	case old != nil && old.Ranges > 0 && leave == nil:
		return old
	case old != nil:
		return c.move(ctx, server, address, leave, also, open)
	}
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		if was, err := q.LudusServer(ctx); err != nil {
			return err
		} else if was != "" && was != server {
			return ErrMoving // an Admin connected another one meanwhile
		}
		if err := q.SetLudusServer(ctx, db.SetLudusServerParams{Server: server, ServerUrl: address}); err != nil || also == nil {
			return err
		}
		return also(q)
	})
	if err != nil {
		return err
	}
	return open()
}

// moveWait is how long work that already runs may hold up leaving a server: a call to one that is gone ends within
// Config.Timeout.
const moveWait = time.Minute

type pinKey struct{}

// Pin ties the calls made with ctx to the server Guildhall works with now. What such work reads of a person or a Range is
// that server's, so once Guildhall has left it, the calls are refused with ErrMoving. It is for work that holds no claim.
func (c *Client) Pin(ctx context.Context) context.Context {
	return context.WithValue(ctx, pinKey{}, c.moves.Load())
}

// move leaves one Ludus server for another. The new one may have users and Ranges under the IDs Guildhall knows from the
// old, so all of that is forgotten: Guildhall's Ranges, which leave gives up, people's Ludus users, what was installed. And
// nothing that read an ID before may use it after: every call is refused until all that held a claim (db.Claim)
// when the records went has let go. So the caller must hold none.
func (c *Client) move(ctx context.Context, server, address string, leave *Leave, also func(*db.Queries) error, open func() error) error {
	if !c.moving.CompareAndSwap(false, true) {
		return ErrMoving
	}
	defer c.moving.Store(false)
	wctx, cancel := context.WithTimeout(ctx, moveWait)
	defer cancel()
	if err := c.pool.Unclaimed(wctx); err != nil { // what it got from the old server is written before that is forgotten
		if ctx.Err() == nil && wctx.Err() != nil {
			return SetupError("Guildhall still waits for work it began on the old server. Nothing was changed. Try again in a minute.")
		}
		return err
	}
	var lost []db.Range
	err := c.pool.Write(ctx, func(q *db.Queries) error {
		n, err := q.CountInLudus(ctx)
		if err != nil {
			return err
		}
		if n.Ranges > 0 {
			if leave == nil {
				was, err := q.GetLudusConnection(ctx)
				return cmp.Or(err, error(&OtherServerError{URL: was.ServerUrl, Ranges: n.Ranges, Attempts: n.Attempts}))
			}
			// A Submit that waits on one is then graded as on any Range that is gone; an Exam's is given back.
			if lost, err = q.DropRangesInLudus(ctx); err != nil {
				return err
			}
			for _, x := range lost {
				if err := q.EndTestDeploy(ctx, db.EndTestDeployParams{RangeID: x.ID, State: "failed", Problem: "The Ludus server it ran on is gone."}); err != nil {
					return err
				}
			}
			if err := leave.Record(ctx, q, lost); err != nil {
				return err
			}
		}
		if err := q.ForgetLudusServer(ctx, address, db.At(time.Now())); err != nil {
			return err
		}
		if err := q.SetLudusServer(ctx, db.SetLudusServerParams{Server: server, ServerUrl: address}); err != nil || also == nil {
			return err
		}
		return also(q)
	})
	if err != nil {
		return err
	}
	c.log.Warn("Guildhall now works with another Ludus server; people get new Ludus users there", "url", address, "ranges_given_up", len(lost))
	c.moves.Add(1)
	// However long that takes: a holder lets go once its call ends. Until then everyone reads ErrMoving.
	for {
		octx, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		err := c.pool.Unclaimed(octx)
		stop()
		if err == nil {
			return open()
		}
		c.log.Error("Guildhall calls no Ludus yet: work from before the move to another server has not ended", "err", err)
		time.Sleep(time.Second)
	}
}

// ready is the link to call Ludus on. The first call to an address Guildhall has not worked with yet, as after a change of
// LUDUS_URL or of the certificate, first finds out whether it is the same server. If it is another, that call and those
// beside it are refused, as they were made for the old one.
func (c *Client) ready(ctx context.Context) (*link, error) {
	l := c.current()
	if l == nil {
		return nil, c.Settings().Err
	}
	l.mu.Lock()
	err := l.halt()
	l.mu.Unlock()
	settled := l.settled.Load() // before the pin is compared, as a move counts first and settles last
	pin, pinned := ctx.Value(pinKey{}).(int64)
	switch {
	case err != nil || c.bare:
		return l, err
	case c.moving.Load() || pinned && pin != c.moves.Load():
		return nil, ErrMoving
	case settled:
		return l, nil
	}
	_, server, err := c.on(l).identify(ctx)
	if err != nil {
		return nil, err
	}
	open := func() error { l.settled.Store(true); l.other.Store(nil); return nil }
	if old, err := c.old(ctx, server); err != nil {
		return nil, err
	} else if old != nil && old.Ranges == 0 {
		go func() { // apart, as the caller may hold a claim
			err := c.adopt(context.WithoutCancel(ctx), server, l.url, nil, func(*db.Queries) error {
				if c.current() != l { // an Admin connected another one meanwhile
					return ErrMoving
				}
				return nil
			}, func() error {
				c.mu.Lock()
				if c.link == l && old.URL != l.url {
					c.endpoint = c.cfg.Endpoint // the old server's went with it (ForgetLudusServer)
				}
				c.mu.Unlock()
				c.notify()
				return open()
			})
			if err != nil && !errors.Is(err, ErrMoving) {
				c.log.Error("could not move to another Ludus server; the next call tries again", "err", err)
			}
		}()
		return nil, ErrMoving
	}
	if err := c.adopt(ctx, server, l.url, nil, nil, open); err != nil {
		var other *OtherServerError
		if errors.As(err, &other) {
			l.other.Store(other)
		}
		return nil, err
	}
	return l, nil
}

// Do sends one request to the Ludus API under /api/v2 with the admin key and
// decodes a 2xx JSON reply into out (nil discards it). It is for calls this
// client has no method for yet, such as the live suite's Range calls.
func (c *Client) Do(ctx context.Context, method, path, contentType string, body io.Reader, out any) error {
	return c.do(ctx, method, "/api/v2"+path, contentType, body, out)
}

func (c *Client) do(ctx context.Context, method, path, contentType string, body io.Reader, out any) error {
	l, err := c.ready(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, l.url+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-KEY", l.key)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	user, leave, err := c.saving(ctx, l, path)
	if err != nil {
		return err
	}
	res, err := l.http.Do(req)
	leave(err == nil) // Ludus saves the user before it does what it was asked
	if err != nil {
		return err
	}
	defer res.Body.Close()
	answer := json.NewDecoder(io.LimitReader(res.Body, maxAnswer))
	if res.StatusCode/100 != 2 {
		var e struct {
			Error string `json:"error"`
		}
		answer.Decode(&e)
		if gone := stale(res.StatusCode, e.Error); gone {
			user.answered(true)
			return fmt.Errorf("%w (%w)", ErrRecord, &StatusError{Status: res.StatusCode, Message: strings.ReplaceAll(e.Error, l.key, "(key)")})
		}
		// A message is shown and logged, so it never carries the key, whatever the server answers.
		return &StatusError{Status: res.StatusCode, Message: strings.ReplaceAll(e.Error, l.key, "(key)")}
	}
	user.answered(false)
	if out == nil {
		return nil
	}
	return answer.Decode(out)
}

// Seal encrypts key for the database with Guildhall's secret, for use with address alone.
func Seal(secret []byte, key, address string) ([]byte, error) {
	aead, err := sealer(secret)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	rand.Read(nonce)
	return aead.Seal(nonce, nonce, []byte(key), []byte(address)), nil
}

// Unseal is the key Seal encrypted for address, or "" when it was not, or with another secret.
func Unseal(secret, sealed []byte, address string) string {
	aead, err := sealer(secret)
	if err != nil || len(sealed) < aead.NonceSize() {
		return ""
	}
	key, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], []byte(address))
	if err != nil {
		return ""
	}
	return string(key)
}

func sealer(secret []byte) (cipher.AEAD, error) {
	if len(secret) == 0 {
		return nil, errors.New("Guildhall has no key file to encrypt a key with")
	}
	k := sha256.Sum256(secret)
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
