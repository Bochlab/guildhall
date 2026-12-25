// Package tunnel is Guildhall's way into Ranges: a WireGuard client inside this process, as the Ludus user the admin key
// belongs to. It makes no network interface and needs no capability, listens on nothing and forwards nothing, so a VM
// in a Range cannot open a connection to Guildhall through it.
package tunnel

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
)

const (
	// dialTimeout outlasts the 15 seconds WireGuard waits for an answer before it makes a new session, as after the
	// Ludus server restarted its own.
	dialTimeout = 25 * time.Second
	// stale is the age at which the last handshake says the tunnel is down: a working one makes a new one about every
	// two minutes, with traffic or without.
	stale = 180 * time.Second
	// lookupTimeout is how long a name server may take to say where the Ludus WireGuard server is.
	lookupTimeout = 10 * time.Second
	// host is the Ludus server inside the tunnel. Its API answers there, and a refusal is an answer too.
	host = "198.51.100.1"
)

// routes are what goes into the tunnel: the Ludus server and every Range network. The config Ludus makes names only
// the Ranges its user reaches at that moment, so Guildhall sets its own.
var routes = []string{host + "/32", "10.0.0.0/8"}

// Status is how the tunnel is now.
type Status struct {
	User      string    // the Ludus user whose WireGuard identity it is
	Endpoint  string    // the Ludus WireGuard server
	Handshake time.Time // when the server last answered; zero is never
	Err       error     // why there is no tunnel to use yet
}

// Up reports whether the server answered lately. Right after it stopped answering, Up is still true: Check tells.
func (s Status) Up() bool { return s.Err == nil && time.Since(s.Handshake) < stale }

// Ludus is what the tunnel needs of the ludus.Client.
type Ludus interface {
	Self(context.Context) (ludus.User, error)
	WireGuard(ctx context.Context, userID string) (string, error)
	Endpoint() string         // in place of the config's, unless empty
	Changed() <-chan struct{} // another server, key or endpoint
}

type Tunnel struct {
	ludus Ludus
	log   *slog.Logger
	// lookup finds a host's addresses, and retry is the pause between two tries while the tunnel is down; tests set both.
	lookup func(ctx context.Context, network, host string) ([]netip.Addr, error)
	retry  time.Duration

	mu   sync.Mutex // never held during a call to Ludus or a name server
	link *link      // only Run changes it
	user string
	err  error
}

func New(lc Ludus, log *slog.Logger) *Tunnel {
	return &Tunnel{ludus: lc, log: log, lookup: net.DefaultResolver.LookupNetIP, retry: time.Minute, err: errors.New("not set up yet")}
}

// Run opens the tunnel and keeps it: after a change of the Ludus connection at once, and while it is down once a minute,
// it asks Ludus for the config and looks the server's name up again, as its address may be another by now. When both
// are as they were, WireGuard connects again by itself. It returns when ctx ends.
func (t *Tunnel) Run(ctx context.Context) {
	var said string
	var asked time.Time
	changed := false // the open tunnel may be the wrong one
	for {
		if changed || !t.Status().Up() && time.Since(asked) > t.retry {
			if err := jobs.Safely(ctx, func(ctx context.Context) error { t.sync(ctx, changed); return nil }); err != nil {
				t.log.Error("the tunnel into Ranges", "err", err)
			}
			asked, changed = time.Now(), false
		}
		now := "up"
		if s := t.Status(); s.Err != nil {
			now = s.Err.Error()
		} else if !s.Up() {
			now = "no answer from the Ludus WireGuard server at " + s.Endpoint
		}
		if now != said && ctx.Err() == nil {
			t.log.Info("the tunnel into Ranges", "state", now)
			said = now
		}
		select {
		case <-ctx.Done():
			t.mu.Lock()
			t.link.close()
			t.link, t.err = nil, errors.New("Guildhall is stopping")
			t.mu.Unlock()
			return
		case <-t.ludus.Changed():
			changed = true
		case <-time.After(min(10*time.Second, t.retry)):
		}
	}
}

// sync asks Ludus for the config of the key's own user and opens the tunnel it describes. The one that is open stays
// when nothing changed, and is pointed at the server's new address when only that did. After a change of the connection
// it is closed when there is no new one.
func (t *Tunnel) sync(ctx context.Context, changed bool) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	t.mu.Lock()
	old, user := t.link, t.user
	t.mu.Unlock()
	now, c, err := t.config(ctx)
	if err == nil {
		user = now
	} else if old != nil && !changed {
		c, err = old.config, nil // Ludus not answering says nothing about the tunnel there is
	}
	var at netip.AddrPort
	if err == nil {
		at, err = t.resolve(ctx, c.named, old)
	}
	l := old
	switch {
	case err != nil && (old == nil || changed):
		l = nil
	case err != nil:
		err = nil // no name server answers: the address there is may still be right
	case old == nil || old.config != c:
		if l, err = open(c, at); err != nil && !changed {
			l = old
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if l != nil && l == old && at.IsValid() && at != l.at {
		if perr := l.point(at); perr != nil {
			t.log.Error("cannot point the tunnel into Ranges at the new address of the Ludus WireGuard server", "address", at, "err", perr)
		} else {
			t.log.Info("the Ludus WireGuard server has another address", "name", c.named, "address", at)
		}
	}
	if l != old {
		old.close()
	}
	t.link, t.user, t.err = l, user, err
	if l != nil {
		t.err = nil
	}
}

// config is a WireGuard config Ludus made, as Guildhall uses it. No error quotes one: it holds the private key.
type config struct {
	text, override string // override is the endpoint an Admin set in place of text's
	priv, pub      string // hex
	addr           netip.Addr
	named          string // host:port of the Ludus WireGuard server
}

func (t *Tunnel) config(ctx context.Context) (user string, c config, err error) {
	u, err := t.ludus.Self(ctx)
	if err != nil {
		return "", c, fmt.Errorf("cannot ask Ludus whose key this is: %w", err)
	}
	text, err := t.ludus.WireGuard(ctx, u.UserID)
	if err != nil {
		return "", c, fmt.Errorf("cannot fetch the WireGuard config of the Ludus user %s: %w", u.UserID, err)
	}
	c, err = parse(text, t.ludus.Endpoint())
	return u.UserID, c, err
}

func parse(text, override string) (config, error) {
	v := map[string]string{}
	for l := range strings.Lines(text) {
		if k, x, ok := strings.Cut(l, "="); ok {
			v[strings.TrimSpace(k)] = strings.TrimSpace(x)
		}
	}
	bad := func(what string) (config, error) {
		return config{}, errors.New("the WireGuard config from Ludus has no usable " + what)
	}
	c := config{text: text, override: override, named: cmp.Or(override, v["Endpoint"])}
	var err error
	if c.priv, err = hexKey(v["PrivateKey"]); err != nil {
		return bad("PrivateKey")
	}
	if c.pub, err = hexKey(v["PublicKey"]); err != nil {
		return bad("PublicKey")
	}
	addr, err := netip.ParsePrefix(v["Address"])
	if err != nil {
		return bad("Address")
	}
	c.addr = addr.Addr()
	return c, nil
}

// resolve finds the address of named, host:port, as the device takes an IP address only. Of several it stays at the
// one old uses, and else takes an IPv4 one first.
func (t *Tunnel) resolve(ctx context.Context, named string, old *link) (netip.AddrPort, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	unusable := func(err error) (netip.AddrPort, error) {
		return netip.AddrPort{}, fmt.Errorf("the WireGuard address %s cannot be used from here (%w): set another one on the Admin page Ludus", named, err)
	}
	host, p, err := net.SplitHostPort(named)
	if err != nil {
		return unusable(err)
	}
	port, err := strconv.ParseUint(p, 10, 16)
	if err != nil {
		return unusable(err)
	}
	addrs, err := t.lookup(ctx, "ip", host)
	if err != nil {
		return unusable(err)
	}
	var at netip.AddrPort
	for _, a := range addrs {
		x := netip.AddrPortFrom(a.Unmap(), uint16(port))
		if old != nil && x == old.at {
			return x, nil
		}
		if !at.IsValid() || x.Addr().Is4() && !at.Addr().Is4() {
			at = x
		}
	}
	if !at.IsValid() {
		return unusable(errors.New("the name has no address"))
	}
	return at, nil
}

// Status is how the tunnel is now, without asking anyone.
func (t *Tunnel) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.link == nil {
		return Status{Err: t.err}
	}
	return Status{User: t.user, Endpoint: t.link.at.String(), Handshake: t.link.handshake()}
}

// Dial opens a connection to addr, in a Range.
func (t *Tunnel) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	t.mu.Lock()
	l, err := t.link, t.err
	t.mu.Unlock()
	if l == nil {
		return nil, fmt.Errorf("no tunnel: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	return l.net.DialContext(ctx, network, addr)
}

// Check asks the Ludus server through the tunnel, until ctx ends or dialTimeout passes: nil means the tunnel works
// at this moment, whatever a Range does.
func (t *Tunnel) Check(ctx context.Context) error {
	c, err := t.Dial(ctx, "tcp", host+":8080")
	if err != nil {
		if strings.Contains(err.Error(), "refused") {
			return nil
		}
		return err
	}
	return c.Close()
}

// link is one open WireGuard device and the network stack behind it.
type link struct {
	config
	at  netip.AddrPort // the server's address, looked up
	dev *device.Device
	net *netstack.Net
}

// open opens the tunnel c describes, to the server at the address at. Whether that answers, only handshake tells.
func open(c config, at netip.AddrPort) (*link, error) {
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{c.addr}, nil, device.DefaultMTU)
	if err != nil {
		return nil, err
	}
	l := &link{config: c, at: at, net: stack,
		dev: device.NewDevice(tun, conn.NewDefaultBind(), &device.Logger{Verbosef: device.DiscardLogf, Errorf: device.DiscardLogf})}
	set := fmt.Sprintf("private_key=%s\npublic_key=%s\nendpoint=%s\npersistent_keepalive_interval=25\nreplace_allowed_ips=true\n", c.priv, c.pub, at)
	for _, r := range routes {
		set += "allowed_ip=" + r + "\n"
	}
	if l.dev.IpcSet(set) != nil || l.dev.Up() != nil {
		l.close()
		return nil, errors.New("WireGuard refused the config from Ludus")
	}
	return l, nil
}

// point sends what follows to the server's new address; the connections in the tunnel stay.
func (l *link) point(at netip.AddrPort) error {
	if l.dev.IpcSet(fmt.Sprintf("public_key=%s\nupdate_only=true\nendpoint=%s\n", l.pub, at)) != nil {
		return errors.New("WireGuard refused the address")
	}
	l.at = at
	return nil
}

func (l *link) close() {
	if l != nil {
		l.dev.Close()
	}
}

// handshake is when the server last completed one; zero is never.
func (l *link) handshake() time.Time {
	s, err := l.dev.IpcGet()
	if err != nil {
		return time.Time{}
	}
	var sec, nsec int64
	for line := range strings.Lines(s) {
		k, x, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch k {
		case "last_handshake_time_sec":
			sec, _ = strconv.ParseInt(x, 10, 64)
		case "last_handshake_time_nsec":
			nsec, _ = strconv.ParseInt(x, 10, 64)
		}
	}
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, nsec)
}

func hexKey(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != device.NoisePrivateKeySize {
		return "", errors.New("not a key")
	}
	return hex.EncodeToString(b), nil
}
