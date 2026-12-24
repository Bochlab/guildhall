package catalog

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/hosting"
	"github.com/Bochlab/guildhall/internal/identity"
)

// HandoffTTL is how long a launch's handoff may be redeemed: long enough for a browser to open a window.
const HandoffTTL = 2 * time.Minute

// UseDelivery sets the publisher site: a publisher's AU launches only while it is ready. ttl is how long a
// launch's handoff may be redeemed; 0 is HandoffTTL.
func (c *Catalog) UseDelivery(h *hosting.Hosting, ttl time.Duration) {
	c.delivery, c.handoffTTL = h, cmp.Or(ttl, HandoffTTL)
}

const deliveryClosed = "This AU comes from another publisher and plays only from Guildhall's separate publisher site, which is blocked. An Admin can see why on the Admin page Ludus."

// DeliveryError refuses a request on the publisher site: the handoff or lease is unknown, spent or expired, or the
// launch, the login or the person's access to the version is over. Outcome says which, for the log; the person sees
// only that the delivery is closed.
type DeliveryError struct{ Outcome string }

func (e *DeliveryError) Error() string { return "this delivery is closed: " + e.Outcome }

// ErrFetchUsed answers a fetch after the first.
var ErrFetchUsed = errors.New("the fetch was used")

// Delivered is a request's launch on the publisher site, once every check passed.
type Delivered struct {
	Launch  int64
	Version int64
	files   map[string]bool // the package's files a browser may read
	row     db.DeliveryRow
	find    db.DeliveryParams
	au      PackageAU
}

// Serves reports whether path, as the browser asked it under /content/, is a file of the leased version's package
// that the publisher's AU may load. Guildhall's own entries are not; nothing else is guessed.
func (d Delivered) Serves(path string) bool {
	return d.files[path] && !strings.HasPrefix(path, "guildhall/")
}

// tokenDigest is the SHA-256 of a token Guildhall handed out; only digests are stored.
func tokenDigest(token string) []byte {
	s := sha256.Sum256([]byte(token))
	return s[:]
}

// delivered checks the delivery find names, now: it has not ended, its launch is still the registration's active one, its
// login is live, and the person who holds it may still launch that AU of that version (the Learn rule, which keeps a
// bound Exam sitting on its version and moves everyone else to a newly approved one) by one of the very grants it was
// launched with. The first refusal of the launch, the login or access ends the delivery and its session for good: access
// given back later needs a new launch.
func (c *Catalog) delivered(ctx context.Context, row db.DeliveryRow, find db.DeliveryParams, who func(context.Context, []byte) (Viewer, error)) (Delivered, error) {
	d := Delivered{Launch: row.LaunchID, Version: row.CourseID, row: row, find: find, files: map[string]bool{}}
	why := ""
	var t launchTarget
	switch {
	case row.State != "active":
		return d, &DeliveryError{"launch over"}
	case row.Ended:
		why = "delivery ended"
	default:
		var err error
		if t, why, err = c.holds(ctx, row, who); err != nil {
			return d, err
		}
	}
	if why != "" {
		err := c.pool.Tx(ctx, func(tx *db.Tx) error {
			ctx, q := db.InTx(ctx, tx), db.New(tx)
			h, err := c.hold(ctx, q, row.RegistrationID)
			if err != nil {
				return err
			}
			if h.launch == row.LaunchID {
				if err := h.end(ctx); err != nil {
					return err
				}
				if err := h.save(ctx); err != nil {
					return err
				}
			}
			return q.EndDelivery(ctx, row.LaunchID)
		})
		return d, cmp.Or[error](err, &DeliveryError{why})
	}
	d.au = t.au
	for _, f := range t.files {
		d.files[f.Path] = true
	}
	return d, nil
}

// holds says why a delivery's login or access no longer holds; empty while they do.
func (c *Catalog) holds(ctx context.Context, row db.DeliveryRow, who func(context.Context, []byte) (Viewer, error)) (launchTarget, string, error) {
	v, err := who(ctx, row.Login)
	if err != nil && !errors.Is(err, identity.ErrNoSession) {
		return launchTarget{}, "", err
	}
	if err != nil || v.ID != row.PersonID {
		return launchTarget{}, "login over", nil
	}
	t, err := c.target(ctx, v, row.Slug, int(row.AuIndex))
	var ce *ClosedError
	switch {
	case err != nil && !errors.Is(err, ErrNoCourse) && !errors.Is(err, ErrNoAU) && !errors.As(err, &ce):
		return t, "", err
	case err != nil || t.version != row.CourseID || t.sitting != row.Sitting || t.au.Kind != "publisher",
		!slices.ContainsFunc(row.Grants, func(g string) bool { return slices.Contains(t.grants, g) }):
		return t, "access over", nil
	}
	return t, "", nil
}

// underLaunch runs f with the delivery's registration held, while its launch is still the active one and the delivery
// has not ended, and keeps what f does as one, or nothing of it when f refuses.
func (c *Catalog) underLaunch(ctx context.Context, d Delivered, f func(ctx context.Context, h *held) error) error {
	return c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx, q := db.InTx(ctx, tx), db.New(tx)
		h, err := c.hold(ctx, q, d.row.RegistrationID)
		if err != nil {
			return err
		}
		if row, err := q.Delivery(ctx, d.find); err != nil {
			return err
		} else if row.Ended || h.launch != d.Launch {
			return &DeliveryError{"launch over"}
		}
		if err := f(ctx, h); err != nil {
			return err
		}
		return h.save(ctx)
	})
}

// Handoff trades the single-use handoff of the launch on label host for its lease, once and only while the handoff is
// fresh and the launch, its login and the person's access all hold. It returns the lease and the AU's entry on the
// launch's address, with the launch parameters. A refusal of the handoff changes nothing.
//
// login is the key of the login the browser sent, for one comparison: on Guildhall's own host name only the very login that
// launched may open the link. So a link passed on opens in no browser but the one whose cookie rule was tried at the
// launch (noCookieRule), and Guildhall's page is the only way in.
func (c *Catalog) Handoff(ctx context.Context, host, handoff string, login []byte, who func(context.Context, []byte) (Viewer, error)) (lease, at string, launch int64, err error) {
	find := db.DeliveryParams{Now: db.At(time.Now()), Host: host, HandoffHash: tokenDigest(handoff)}
	row, err := db.Or(ctx, c.pool).Delivery(ctx, find)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", "", 0, &DeliveryError{"unknown handoff"}
	case err != nil:
		return "", "", 0, err
	case row.Redeemed:
		return "", "", row.LaunchID, &DeliveryError{"handoff used"}
	case row.HandoffExpired:
		return "", "", row.LaunchID, &DeliveryError{"handoff expired"}
	case c.delivery.SharesHost() && !bytes.Equal(login, row.Login):
		return "", "", row.LaunchID, &DeliveryError{"another login"}
	}
	d, err := c.delivered(ctx, row, find, who)
	if err != nil {
		return "", "", row.LaunchID, err
	}
	lease = rand.Text() + rand.Text()
	err = c.underLaunch(ctx, d, func(ctx context.Context, h *held) error {
		n, err := h.q.RedeemHandoff(ctx, db.RedeemHandoffParams{Now: db.At(time.Now()), LeaseHash: tokenDigest(lease), LaunchID: row.LaunchID, HandoffHash: tokenDigest(handoff)})
		if err == nil && n == 0 {
			err = &DeliveryError{"handoff used"}
		}
		if err != nil {
			return err
		}
		at, err = entry(h.Registration, h.session, d.au.URL, c.delivery.Launch(host))
		return err
	})
	return lease, at, row.LaunchID, err
}

// auAddress is where an AU is served under a launch's address: /content/ and its path escaped, then its own query
// as a URI holds it (uriQuery).
func auAddress(auURL string) string {
	path, query, _ := strings.Cut(auURL, "?")
	u := url.URL{Path: "/content/" + path}
	if query != "" {
		return u.EscapedPath() + "?" + uriQuery(query)
	}
	return u.EscapedPath()
}

// maxAUAddress is the longest auAddress an AU may have: with an origin of the longest DNS name (253 characters) and a
// port, and the launch's label, the address stays within the 2,048 characters any browser and LRS takes.
const maxAUAddress = 2048 - len("https://") - 253 - len(":65535") - len("/abcdefghijklmnopqrstuvwxyz")

// uriQuery is query with every byte RFC 3986 does not allow in a query percent-encoded (a space, a non-ASCII letter,
// |, [ and the rest), and a % that starts no escape too; what is allowed stays as it is. A browser sends the AU the
// same values, decoded.
func uriQuery(query string) string {
	var b strings.Builder
	for i := 0; i < len(query); i++ {
		c := query[i]
		switch {
		case c == '%' && i+2 < len(query) && isHex(query[i+1]) && isHex(query[i+2]),
			'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', strings.IndexByte("-._~!$&'()*+,;=:@/?", c) >= 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func isHex(c byte) bool { return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' }

// Lease checks a request on host holding lease: the delivery it was handed for, and every check of delivered, now.
func (c *Catalog) Lease(ctx context.Context, host, lease string, who func(context.Context, []byte) (Viewer, error)) (Delivered, error) {
	if lease == "" {
		return Delivered{}, &DeliveryError{"no lease"}
	}
	find := db.DeliveryParams{Now: db.At(time.Now()), Host: host, LeaseHash: tokenDigest(lease)}
	row, err := db.Or(ctx, c.pool).Delivery(ctx, find)
	if err != nil {
		return Delivered{}, db.NoRow(err, &DeliveryError{"unknown lease"})
	}
	return c.delivered(ctx, row, find, who)
}

// Fetch answers the cmi5 fetch of a leased launch with its token, once: of any number at once exactly one gets it, and
// every other is ErrFetchUsed.
func (c *Catalog) Fetch(ctx context.Context, d Delivered) (token string, err error) {
	err = c.underLaunch(ctx, d, func(_ context.Context, h *held) error {
		var ok bool
		if token, ok = h.Fetch(h.session); !ok {
			return ErrFetchUsed
		}
		return nil
	})
	return token, err
}

// XAPIBody bounds the body of one xAPI request.
const XAPIBody = 1 << 20

// XAPI answers an xAPI request of the launch leased on host, which carried token. The caller reads the whole body first:
// every check here is made once it came, so a request that waited on its body is judged by the delivery, launch and
// access as they are then. It returns the launch (0 when the lease names none). A *DeliveryError or a *cmi5.Refusal
// stored nothing.
func (c *Catalog) XAPI(ctx context.Context, host, lease string, who func(context.Context, []byte) (Viewer, error), token string, req cmi5.Request) (cmi5.Answer, int64, error) {
	d, err := c.Lease(ctx, host, lease, who)
	if err != nil {
		return cmi5.Answer{}, d.Launch, err
	}
	var a cmi5.Answer
	err = c.underLaunch(ctx, d, func(ctx context.Context, h *held) error {
		if !h.session.Holds(token) {
			return &cmi5.Refusal{Status: 403, Rule: "not the launch's token"}
		}
		if req.Resource == "statements" {
			if h.Course, err = c.withForeign(ctx, h.q, h.Course, d.row.Slug, d.Version); err != nil {
				return err
			}
		}
		a, err = h.Serve(ctx, h.session, req)
		return err
	})
	return a, d.Launch, err
}

// withForeign is course with the publisher IDs of every other version of slug: an AU reports on none of them.
func (c *Catalog) withForeign(ctx context.Context, q *db.Queries, course *cmi5.Course, slug string, version int64) (*cmi5.Course, error) {
	others, err := q.OtherVersions(ctx, db.OtherVersionsParams{Slug: slug, ID: version})
	if err != nil {
		return nil, err
	}
	co := *course
	co.Foreign = map[string]bool{}
	maps.Copy(co.Foreign, course.Foreign)
	for _, id := range others {
		p, err := c.playable(ctx, q, id)
		if err != nil {
			return nil, err
		}
		co.Foreign[p.m.CourseID] = false
		for _, a := range p.m.AUs {
			co.Foreign[a.ID] = true
			for _, b := range a.Blocks {
				if _, ok := co.Foreign[b]; !ok {
					co.Foreign[b] = false
				}
			}
		}
	}
	delete(co.Foreign, co.Publisher) // the same course, block or AU in another version is this one's
	for _, a := range co.AUs {
		delete(co.Foreign, a.Publisher)
		for _, b := range a.Blocks {
			delete(co.Foreign, b)
		}
	}
	return &co, nil
}

// packages keeps the ZIPs last served, up to packageCache bytes, so a page's files do not each read the database.
type packages struct {
	mu      sync.Mutex
	zips    []servedZip // the last used last
	loading sync.Mutex  // held while a ZIP is read from the database
	skips   sync.Mutex  // held while an entryReader reads up to its place
}

type servedZip struct {
	version int64
	size    int
	zr      *zip.Reader
}

const packageCache = 128 << 20

func (p *packages) get(version int64) *zip.Reader {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.zips, func(z servedZip) bool { return z.version == version })
	if i < 0 {
		return nil
	}
	z := p.zips[i]
	p.zips = append(slices.Delete(p.zips, i, i+1), z)
	return z.zr
}

func (p *packages) put(z servedZip) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.zips = append(slices.DeleteFunc(p.zips, func(o servedZip) bool { return o.version == z.version }), z)
	total := 0
	for i := len(p.zips) - 1; i >= 0; i-- {
		if total += p.zips[i].size; total > packageCache && i < len(p.zips)-1 {
			p.zips = slices.Delete(p.zips, 0, i+1)
			return
		}
	}
}

// Content is the file at path of the leased version's package, for the caller to close.
func (c *Catalog) Content(ctx context.Context, d Delivered, path string) (io.ReadSeekCloser, error) {
	zr, err := c.packages.load(ctx, db.Or(ctx, c.pool), d.Version)
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == path {
			return &entryReader{ctx: ctx, f: f, skips: &c.packages.skips}, nil
		}
	}
	return nil, fmt.Errorf("the package of version %d has no file its manifest names", d.Version)
}

// load is get, or the ZIP from the database: one at a time, so a class that opens a Course together reads it once.
func (p *packages) load(ctx context.Context, q *db.Queries, version int64) (*zip.Reader, error) {
	if zr := p.get(version); zr != nil {
		return zr, nil
	}
	p.loading.Lock()
	defer p.loading.Unlock()
	if zr := p.get(version); zr != nil {
		return zr, nil
	}
	b, err := q.GetCoursePackageZip(ctx, version)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	p.put(servedZip{version, len(b), zr})
	return zr, nil
}

// entryReader reads a file of a ZIP from any place without holding it: a big video is asked for in ranges, by a whole
// class. What is compressed can only be read from its start, so a place further on is reached by reading up to it, one
// file at a time (skips), as that is the processor's work.
type entryReader struct {
	ctx      context.Context
	f        *zip.File
	skips    *sync.Mutex
	rc       io.ReadCloser
	at, want int64 // where rc stands, and where the next read is from
}

func (e *entryReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += e.want
	case io.SeekEnd:
		offset += int64(e.f.UncompressedSize64)
	}
	if offset < 0 {
		return 0, errors.New("a place before the start of the file")
	}
	e.want = offset
	return offset, nil
}

func (e *entryReader) Read(b []byte) (int, error) {
	if e.want >= int64(e.f.UncompressedSize64) {
		return 0, io.EOF
	}
	if e.rc == nil || e.want < e.at {
		e.Close()
		var err error
		if e.rc, err = e.f.Open(); err != nil {
			return 0, err
		}
		e.at = 0
	}
	if e.at < e.want {
		if err := e.skip(); err != nil {
			return 0, err
		}
	}
	n, err := e.rc.Read(b)
	e.at += int64(n)
	e.want = e.at
	return n, err
}

// skip reads up to want, in parts, so that who has gone holds up nobody.
func (e *entryReader) skip() error {
	for e.at < e.want {
		if err := e.ctx.Err(); err != nil {
			return err
		}
		e.skips.Lock()
		n, err := io.CopyN(io.Discard, e.rc, min(e.want-e.at, 4<<20))
		e.skips.Unlock()
		e.at += n
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *entryReader) Close() error {
	if e.rc == nil {
		return nil
	}
	rc := e.rc
	e.rc = nil
	return rc.Close()
}
