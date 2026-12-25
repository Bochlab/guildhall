package tunnel_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
	"github.com/Bochlab/guildhall/internal/tunnel"
)

const (
	self = "198.51.100.7" // Guildhall in the tunnel
	vm   = "10.5.10.11"   // a VM in a Range
)

// server is a Ludus server's WireGuard, with one Range VM behind it: both answer on one network stack.
type server struct {
	dev  *device.Device
	net  *netstack.Net
	peer string // Guildhall's public key
	conf string // Guildhall's config, as Ludus hands it out
	key  string // the private key in it
}

func newServer(t *testing.T) *server {
	t.Helper()
	key := func() (private, public []byte) {
		k, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k.Bytes(), k.PublicKey().Bytes()
	}
	private, public := key()
	clientPrivate, clientPublic := key()
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr("198.51.100.1"), netip.MustParseAddr(vm)}, nil, device.DefaultMTU)
	if err != nil {
		t.Fatal(err)
	}
	dev := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(dev.Close)
	if err := errors.Join(dev.IpcSet("private_key="+hex.EncodeToString(private)), dev.Up()); err != nil {
		t.Fatal(err)
	}
	state, err := dev.IpcGet() // up, it has picked its port
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := strings.Cut(state, "listen_port=")
	port, _, _ = strings.Cut(port, "\n")
	b64 := base64.StdEncoding.EncodeToString
	// The AllowedIPs name no Range, as in a config fetched before Guildhall was granted one.
	return &server{dev: dev, net: stack, peer: hex.EncodeToString(clientPublic), key: b64(clientPrivate), conf: fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = %s/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 127.0.0.1:%s\nAllowedIPs = 198.51.100.1/32\nPersistentKeepalive = 25\n",
		b64(clientPrivate), self, b64(public), port)}
}

// up makes the server know Guildhall, and so answer it. Everything not the server's own goes to Guildhall, as if it were a
// router into other networks.
func (s *server) up(t *testing.T) {
	t.Helper()
	if err := s.dev.IpcSet("public_key=" + s.peer + "\nallowed_ip=0.0.0.0/0\n"); err != nil {
		t.Fatal(err)
	}
}

// buffer is a log that goroutines may write to.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) { b.mu.Lock(); defer b.mu.Unlock(); return b.b.Write(p) }
func (b *buffer) String() string              { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

// start runs a tunnel against a fake Ludus that hands out conf.
func start(t *testing.T, conf string) (*tunnel.Tunnel, *buffer) {
	t.Helper()
	fake := fakeludus.New(t)
	fake.SetWireGuard(conf)
	logs := &buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, fake.CertificatePEM(), 0o600); err != nil {
		t.Fatal(err)
	}
	lc, err := ludus.New(t.Context(), ludus.Config{URL: fake.URL, APIKey: fakeludus.Key, CAFile: ca}, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	return run(t, lc, log, logs), logs
}

// run keeps a tunnel until the test ends.
func run(t *testing.T, lc tunnel.Ludus, log *slog.Logger, logs *buffer, set ...func(*tunnel.Tunnel)) *tunnel.Tunnel {
	t.Helper()
	tn := tunnel.New(lc, log)
	for _, f := range set {
		f(tn)
	}
	done := make(chan struct{})
	ctx, stop := context.WithCancel(context.Background())
	go func() { tn.Run(ctx); close(done) }()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("status %+v\n%s", tn.Status(), logs)
		}
		stop()
		<-done
	})
	return tn
}

// connection is a Ludus connection that changes while the tunnel runs.
type connection struct {
	mu             sync.Mutex
	user, conf, ep string
	changed        chan struct{}
}

func (c *connection) set(user, conf, ep string) {
	c.mu.Lock()
	c.user, c.conf, c.ep = user, conf, ep
	c.mu.Unlock()
	c.changed <- struct{}{}
}
func (c *connection) Self(context.Context) (ludus.User, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.user == "" {
		return ludus.User{}, ludus.ErrNotConnected
	}
	return ludus.User{UserID: c.user}, nil
}
func (c *connection) WireGuard(context.Context, string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conf, nil
}
func (c *connection) Endpoint() string         { c.mu.Lock(); defer c.mu.Unlock(); return c.ep }
func (c *connection) Changed() <-chan struct{} { return c.changed }

// Another key is another WireGuard identity, and an Admin may name another address: the tunnel follows both at once,
// and closes when the connection has none to offer.
func TestTheTunnelFollowsTheLudusConnection(t *testing.T) {
	t.Parallel()
	first, second := newServer(t), newServer(t)
	first.up(t)
	second.up(t)
	c := &connection{changed: make(chan struct{})}
	logs := &buffer{}
	tn := run(t, c, slog.New(slog.NewTextHandler(logs, nil)), logs)
	eventually(t, "the missing connection as the reason", func() bool { return errors.Is(tn.Status().Err, ludus.ErrNotConnected) })
	on := func(user string) func() bool {
		return func() bool { s := tn.Status(); return s.Up() && s.User == user && tn.Check(t.Context()) == nil }
	}
	c.set("guildhall", first.conf, "")
	eventually(t, "up as the first user", on("guildhall"))
	c.set("guildhallb", second.conf, "")
	eventually(t, "up as the second user", on("guildhallb"))

	_, port, _ := strings.Cut(tn.Status().Endpoint, ":")
	unreachable := strings.Replace(second.conf, "127.0.0.1:"+port, "ludus.invalid:51820", 1)
	c.set("guildhallb", unreachable, "")
	eventually(t, "an address that does not resolve", func() bool {
		s := tn.Status()
		return s.Err != nil && strings.Contains(s.Err.Error(), "ludus.invalid:51820") && strings.Contains(s.Err.Error(), "set another one")
	})
	c.set("guildhallb", unreachable, "localhost:"+port)
	eventually(t, "up at the address an Admin set", on("guildhallb"))

	c.set("", "", "")
	eventually(t, "closed", func() bool { return errors.Is(tn.Status().Err, ludus.ErrNotConnected) })
}

// names is a name server whose answer changes, or does not come.
type names struct {
	mu      sync.Mutex
	at      []netip.Addr
	asked   int
	silent  bool
	pending int // lookups that wait for an answer now
}

func (n *names) set(at ...string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.at = nil
	for _, a := range at {
		n.at = append(n.at, netip.MustParseAddr(a))
	}
}

func (n *names) lookup(ctx context.Context, _, host string) ([]netip.Addr, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked++
	if n.silent {
		n.pending++
		n.mu.Unlock()
		<-ctx.Done()
		n.mu.Lock()
		n.pending--
		return nil, ctx.Err()
	}
	if len(n.at) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	return n.at, nil
}

// named is s's config with the name ludus.test in place of its address, and the port it has.
func (s *server) named() (conf, port string) {
	_, rest, _ := strings.Cut(s.conf, "Endpoint = 127.0.0.1:")
	port, _, _ = strings.Cut(rest, "\n")
	return strings.Replace(s.conf, "127.0.0.1:", "ludus.test:", 1), port
}

// The Ludus server moved to another address under the same name: while it does not answer, the name is looked up again
// and the open tunnel follows. A name that cannot be looked up for a while changes nothing.
func TestTheTunnelFollowsTheServersNameToANewAddress(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.up(t)
	conf, port := s.named()
	c, logs, dns := &connection{changed: make(chan struct{}, 1)}, &buffer{}, &names{}
	const before = "192.0.2.1" // nobody
	dns.set("2001:db8::1", before)
	c.set("guildhall", conf, "")
	<-c.changed // it is there from the start: a change closes a tunnel whose name nobody knows
	tn := run(t, c, slog.New(slog.NewTextHandler(logs, nil)), logs, func(tn *tunnel.Tunnel) { tn.SetLookup(dns.lookup, 50*time.Millisecond) })
	eventually(t, "open to the first address, the IPv4 one", func() bool { return tn.Status().Endpoint == before+":"+port })

	asked := func() int { dns.mu.Lock(); defer dns.mu.Unlock(); return dns.asked }
	again := func(what string) {
		n := asked()
		eventually(t, what, func() bool { return asked() > n+2 })
	}
	dns.set()
	again("asked while no name server knows it")
	if st := tn.Status(); st.Err != nil || st.Endpoint != before+":"+port {
		t.Fatalf("closed for want of a name server: %+v", st)
	}
	dns.set("192.0.2.2", before) // the address in use is still one of its
	again("asked again")
	if st := tn.Status(); st.Endpoint != before+":"+port {
		t.Fatalf("left an address the name still has: %+v", st)
	}

	dns.set("127.0.0.1")
	eventually(t, "up at the new address", func() bool { st := tn.Status(); return st.Up() && st.Endpoint == "127.0.0.1:"+port })
	if err := tn.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// A name server that does not answer holds up nothing that asks about the tunnel or dials through it.
func TestASlowNameServerHoldsUpNoOne(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.up(t)
	conf, _ := s.named()
	c, logs, dns := &connection{changed: make(chan struct{}, 1)}, &buffer{}, &names{}
	dns.set("127.0.0.1")
	c.set("guildhall", conf, "")
	tn := run(t, c, slog.New(slog.NewTextHandler(logs, nil)), logs, func(tn *tunnel.Tunnel) { tn.SetLookup(dns.lookup, time.Minute) })
	eventually(t, "up", func() bool { return tn.Status().Up() })

	dns.mu.Lock()
	dns.silent = true
	dns.mu.Unlock()
	c.set("guildhall", conf, "ludus-2.test:51820") // looked up before anything changes
	eventually(t, "the lookup", func() bool { dns.mu.Lock(); defer dns.mu.Unlock(); return dns.pending > 0 })
	began := time.Now()
	if st := tn.Status(); !st.Up() {
		t.Fatalf("status during the lookup: %+v", st)
	}
	if err := tn.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Fatalf("waited %s for the name server", d)
	}
	eventually(t, "the lookup given up", func() bool {
		st := tn.Status()
		return st.Err != nil && strings.Contains(st.Err.Error(), "ludus-2.test:51820")
	})
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatal("never: " + what)
}

func TestTheTunnelReachesARangeItsConfigDoesNotName(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.up(t)
	l, err := s.net.ListenTCP(&net.TCPAddr{IP: net.ParseIP(vm), Port: 22})
	if err != nil {
		t.Fatal(err)
	}
	from := make(chan string, 1)
	go func() {
		if c, err := l.Accept(); err == nil {
			from <- c.RemoteAddr().String()
			c.Write([]byte("SSH-2.0-test"))
			c.Close()
		}
	}()
	tn, _ := start(t, s.conf)
	eventually(t, "up", func() bool { return tn.Status().Up() })
	c, err := tn.Dial(t.Context(), "tcp", vm+":22")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if b, _ := io.ReadAll(c); string(b) != "SSH-2.0-test" {
		t.Fatalf("read %q", b)
	}
	if ip, _, _ := net.SplitHostPort(<-from); ip != self {
		t.Fatalf("the VM saw %s, not the key's own user", ip)
	}
	// Nothing listens on the server's 8080 here: a refusal through the tunnel is an answer too.
	if err := tn.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := tn.Status(); st.User == "" || !strings.HasPrefix(st.Endpoint, "127.0.0.1:") {
		t.Fatalf("status %+v", st)
	}
}

// New connections from a Range to Guildhall are impossible: nothing listens in the tunnel, whatever this process or its
// host listens on, and nothing is passed on to another network.
func TestARangeCannotOpenAConnectionThroughTheTunnel(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.up(t)
	open, err := net.Listen("tcp", "0.0.0.0:0") // as Guildhall's own web server listens
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	reached := make(chan string, 8)
	go func() {
		for {
			c, err := open.Accept()
			if err != nil {
				return
			}
			reached <- c.RemoteAddr().String()
			c.Close()
		}
	}()
	port := open.Addr().(*net.TCPAddr).Port
	if c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err != nil { // it does listen
		t.Fatal(err)
	} else {
		c.Close()
		<-reached
	}
	tn, _ := start(t, s.conf)
	eventually(t, "up", func() bool { return tn.Status().Up() })

	dial := func(addr string) error {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		c, err := s.net.DialContext(ctx, "tcp", addr)
		if err == nil {
			c.Close()
		}
		return err
	}
	for _, p := range []int{port, 22, 80, 443, 5432, 8080} {
		// Refused, not timed out: the packet did cross the tunnel, and Guildhall's side turned it down.
		if err := dial(fmt.Sprintf("%s:%d", self, p)); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Fatalf("a Range VM's connection to Guildhall on port %d: %v", p, err)
		}
	}
	// Another network behind Guildhall: its host's loopback and any address it could reach.
	for _, ip := range []string{"127.0.0.1", "192.0.2.80", "10.9.0.1"} {
		if err := dial(fmt.Sprintf("%s:%d", ip, port)); err == nil {
			t.Fatalf("Guildhall passed a Range VM's connection on to %s", ip)
		}
	}
	select {
	case from := <-reached:
		t.Fatalf("a connection from %s reached Guildhall's host", from)
	default:
	}
}

func TestATunnelThatNeverConnectedComesUpByItself(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	tn, logs := start(t, s.conf) // the server does not answer yet
	eventually(t, "opened", func() bool { return tn.Status().Err == nil })
	if st := tn.Status(); !st.Handshake.IsZero() || st.Up() {
		t.Fatalf("status before the server answers: %+v", st)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := tn.Check(ctx); err == nil {
		t.Fatal("a server that is down answered")
	}
	s.up(t)
	eventually(t, "up", func() bool { return tn.Status().Up() })
	if err := tn.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), s.key) {
		t.Fatal("the private key is in the log")
	}
}

func TestAConfigThatCannotBeUsedSaysWhyWithoutTheKey(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	tn, logs := start(t, strings.Replace(s.conf, "Address = "+self, "Address = nowhere", 1))
	eventually(t, "a reason", func() bool { return strings.Contains(tn.Status().Err.Error(), "Address") })
	if _, err := tn.Dial(t.Context(), "tcp", vm+":22"); err == nil || strings.Contains(err.Error(), s.key) {
		t.Fatalf("dial without a tunnel: %v", err)
	}
	if strings.Contains(logs.String(), s.key) {
		t.Fatal("the private key is in the log")
	}
}

func TestAnOldHandshakeIsATunnelThatIsDown(t *testing.T) {
	now := time.Now()
	for age, up := range map[time.Duration]bool{time.Second: true, 130 * time.Second: true, 181 * time.Second: false} {
		if got := (tunnel.Status{Handshake: now.Add(-age)}).Up(); got != up {
			t.Errorf("a handshake %s old: up %v", age, got)
		}
	}
	if (tunnel.Status{}).Up() {
		t.Error("up without a handshake")
	}
}
