// Package fakevm is a fake Range VM for tests: SSH and WinRM as the grader uses them, with canned answers and logs.
package fakevm

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/Bochlab/guildhall/internal/tunnel"
)

// VM is a Range VM at the network edge: an SSH server that lets in the grader's key and answers its commands.
// It is also the tunnel in front of it (ranges.Tunnel), which sends every address to it.
type VM struct {
	l, winRM, desktop net.Listener
	made              time.Time
	over              <-chan struct{} // the test ended

	mu      sync.Mutex
	Key     string // the authorized key line; empty lets no one in
	Answers map[string]Answer
	Dialed  []string // every address the tunnel was asked to reach
	Down    bool     // unreachable, while the tunnel works
	// NoTunnel, when set, is a tunnel that does not work, and how it then is; nil is one that does.
	NoTunnel *tunnel.Status
	// Breaks makes the next connection find the tunnel broken: NoTunnel is Breaks from then on.
	Breaks *tunnel.Status
	// DownHosts are the ends of the addresses ("30.40") the tunnel cannot reach, one VM of a Range down.
	DownHosts []string
	Ran       []string // every command run
	// Logs are the canned events of each log source (auditd, journal), in the text that source prints: the VM
	// answers ausearch and journalctl with those at or after the time their command asks from.
	Logs   map[string][]Event
	NoLogs bool // the log tools are not installed
	// WinLogs are the canned records of each Windows event log, by log name, which the VM answers over WinRM to
	// the grader logging in with the password its VM has in WinPasswords, by the end of the VM's address ("30.40").
	WinLogs      map[string][]WinEvent
	WinPasswords map[string]string
	winFrom      map[string]string // the end of the address each WinRM connection was made to, by its near end
	// TraceFault breaks the grader's query for interrupted logging while the query still ends well: "ausearch" (the
	// audit log cannot be read) on Linux, "cut" (the answer stops after its first log) on Windows.
	TraceFault string
	// MarksFault, when set, fails the grader's read of where the Windows logs stand: exit 1 with it on stderr.
	MarksFault string
	// Flood makes the VM send without end, as one its Trainee controls could, up to maxFlood, at which it only holds the
	// connection: over SSH "stdout", "stderr", "line" (stdout without a line end), "channels" (it opens them) or "banner";
	// over WinRM "body" (one answer), "gzip" (a small answer that unpacks to a large one), "drip" (a byte at a time) or
	// "names" (a small answer, sealed as it should be, whose XML is large once parsed).
	Flood string
	sent  atomic.Int64
	// Hold, when set, keeps every SSH command waiting until it is closed: grading that has not finished.
	Hold   chan struct{}
	shells int // WinRM shells open (Shells)
	// NoTLS makes the remote desktop offer none; DesktopCert is the certificate it shows else.
	NoTLS       bool
	DesktopCert []byte
}

// maxFlood ends a flood, so a grader that reads on fails its test and not the machine.
const maxFlood = 512 << 20

// Sent is how much a flood sent so far.
func (vm *VM) Sent() int64 { return vm.sent.Load() }

func (vm *VM) flood() string { vm.mu.Lock(); defer vm.mu.Unlock(); return vm.Flood }

// pour calls send with chunks until one fails, and holds at maxFlood until the test ends.
func (vm *VM) pour(chunk string, send func([]byte) error) {
	b := bytes.Repeat([]byte(chunk), 32<<10/len(chunk))
	for vm.sent.Load() < maxFlood {
		if send(b) != nil {
			return
		}
		vm.sent.Add(int64(len(b)))
	}
	<-vm.over
}

// Event is one log event at a time, as its source prints it.
type Event struct {
	At   time.Time
	Text string
}

// Answer is what a command prints and its exit code.
type Answer struct {
	Out  string
	Exit uint32
}

// New starts the fake VM.
func New(t testing.TB) *VM {
	t.Helper()
	_, host, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(host)
	if err != nil {
		t.Fatal(err)
	}
	vm := &VM{made: time.Now(), over: t.Context().Done(), Answers: map[string]Answer{}, Logs: map[string][]Event{}, WinLogs: map[string][]WinEvent{}, winFrom: map[string]string{}}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		vm.mu.Lock()
		defer vm.mu.Unlock()
		want, _, _, _, err := ssh.ParseAuthorizedKey([]byte(vm.Key))
		if err != nil || c.User() != "guildhallgrader" || string(want.Marshal()) != string(k.Marshal()) {
			return nil, errors.New("refused")
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	cfg.PreAuthConnCallback = func(c ssh.ServerPreAuthConn) {
		if vm.flood() == "banner" {
			vm.pour("Welcome. ", func(b []byte) error { return c.SendAuthBanner(string(b)) })
		}
	}
	if vm.l, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vm.l.Close() })
	go vm.serve(cfg)
	wl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wl.Close() })
	vm.serveWinRM(wl)

	vm.winRM = wl
	if vm.desktop, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vm.desktop.Close() })
	vm.serveRDP(t, vm.desktop)
	return vm
}

// Dial is a connection to addr through the tunnel: to this VM, whatever addr is.
func (vm *VM) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	vm.mu.Lock()
	vm.Dialed = append(vm.Dialed, addr)
	if vm.Breaks != nil {
		vm.NoTunnel, vm.Breaks = vm.Breaks, nil
	}
	down := vm.Down || vm.NoTunnel != nil
	host, _, _ := net.SplitHostPort(addr)
	for _, h := range vm.DownHosts {
		down = down || strings.HasSuffix(host, "."+h)
	}
	vm.mu.Unlock()
	if down {
		return nil, errors.New("connect: no route to host")
	}
	var d net.Dialer
	if strings.HasSuffix(addr, ":5986") { // WinRM over HTTPS
		c, err := d.DialContext(ctx, "tcp", vm.winRM.Addr().String())
		if ip := strings.Split(host, "."); err == nil && len(ip) == 4 {
			vm.mu.Lock()
			vm.winFrom[c.LocalAddr().String()] = ip[2] + "." + ip[3]
			vm.mu.Unlock()
		}
		return c, err
	}
	if strings.HasSuffix(addr, ":3389") {
		return d.DialContext(ctx, "tcp", vm.desktop.Addr().String())
	}
	return d.DialContext(ctx, "tcp", vm.l.Addr().String())
}

// Check is nil while the tunnel works. One that went silent answers nothing, as on a real network: ctx ends the wait.
func (vm *VM) Check(ctx context.Context) error {
	vm.mu.Lock()
	down := vm.NoTunnel
	vm.mu.Unlock()
	if down == nil {
		return nil
	}
	if down.Up() {
		<-ctx.Done()
		return ctx.Err()
	}
	return errors.New("i/o timeout")
}

// Status is NoTunnel, or a tunnel that connected when the VM was made.
func (vm *VM) Status() tunnel.Status {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if vm.NoTunnel != nil {
		return *vm.NoTunnel
	}
	return tunnel.Status{User: "guildhall", Endpoint: "192.0.2.10:51820", Handshake: vm.made}
}

// Shells is how many WinRM shells were opened and not deleted. A real Windows VM takes only so many.
func (vm *VM) Shells() int { vm.mu.Lock(); defer vm.mu.Unlock(); return vm.shells }

// Set changes the VM under its lock.
func (vm *VM) Set(f func(vm *VM)) { vm.mu.Lock(); f(vm); vm.mu.Unlock() }

// since is the @<unix seconds> a log query asks from; until, the time it asks to, when it does.
var (
	since = regexp.MustCompile(`@(\d+)`)
	until = regexp.MustCompile(`(?:--until @|-te \$\(TZ=UTC LC_ALL=C date -d @)(\d+)`)
)

// logAnswer answers an ausearch or journalctl query from the canned events, as the real tools print them:
// ausearch puts "----" before each event and says "<no matches>" with exit 1 when none is in the window;
// the journal query prints the grader's uid, then one JSON entry per line. Called with mu held.
func (vm *VM) logAnswer(command string) (Answer, bool) {
	if strings.HasPrefix(command, "m='#guildhall-") {
		return vm.tracesAnswer(command), true
	}
	var source string
	switch {
	case strings.Contains(command, "ausearch"):
		source = "auditd"
	case strings.Contains(command, "journalctl"):
		source = "journal"
	default:
		return Answer{}, false
	}
	if vm.NoLogs {
		return Answer{"sudo: " + source + ": command not found\n", 1}, true
	}
	m := since.FindStringSubmatch(command)
	if m == nil {
		return Answer{"no window\n", 2}, true
	}
	from, _ := strconv.ParseInt(m[1], 10, 64)
	to := int64(1 << 62)
	if u := until.FindStringSubmatch(command); u != nil {
		to, _ = strconv.ParseInt(u[1], 10, 64)
	}
	var out strings.Builder
	if source == "journal" {
		out.WriteString("1001\n") // id -u: the grader's uid
	}
	// logind's entries of the grader's sessions, then "#".
	for _, e := range vm.Logs["journal"] {
		var entry struct{ Unit, User string }
		json.Unmarshal([]byte(e.Text), &struct {
			Unit *string `json:"_SYSTEMD_UNIT"`
			User *string `json:"USER_ID"`
		}{&entry.Unit, &entry.User})
		if entry.Unit == "systemd-logind.service" && entry.User == "guildhallgrader" && e.At.Unix() >= from {
			out.WriteString(e.Text + "\n")
		}
	}
	out.WriteString("#\n")
	n := 0
	for _, e := range vm.Logs[source] {
		if e.At.Unix() < from || e.At.Unix() > to {
			continue
		}
		n++
		if source == "auditd" {
			out.WriteString("----\n")
		}
		out.WriteString(e.Text + "\n")
	}
	if source == "auditd" && n == 0 {
		return Answer{out.String() + "<no matches>\n", 1}, true
	}
	return Answer{out.String(), 0}, true
}

// The grader's query for interrupted logging, as the fake reads it: its mark, and the times each section asks from or to.
var (
	traceMark    = regexp.MustCompile(`^m='([^']+)'`)
	traceJournal = regexp.MustCompile(`-n 1 --until @(\d+)`)
	traceUnit    = regexp.MustCompile(`-u auditd\.service --since @(\d+)(?: --until @(\d+))?`)
	traceAudit   = regexp.MustCompile(`--just-one -te \$\(TZ=UTC LC_ALL=C date -d @(\d+)`)
	traceTraces  = regexp.MustCompile(`-m DAEMON_END,CONFIG_CHANGE -ts \$\(TZ=UTC LC_ALL=C date -d @(\d+) '[^']*'\)(?: -te \$\(TZ=UTC LC_ALL=C date -d @(\d+))?`)
)

// tracesAnswer answers the grader's query for interrupted logging from the canned events, in its sections as the
// shell prints them, each opened by "<mark> <name>" and closed by "<mark> rc <exit>": the journal's newest entry
// up to the window's start (short-unix), the auditd unit's journal messages in the window, and when asked, the audit
// log's first record up to the window's start (raw) and its DAEMON_END and CONFIG_CHANGE records in the window. A
// failing command fails its section only, and the query ends well, as the shell's does. Called with mu held.
func (vm *VM) tracesAnswer(command string) Answer {
	mark := traceMark.FindStringSubmatch(command)[1]
	num := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	upTo := func(s string) int64 {
		if s == "" {
			return 1 << 62
		}
		return num(s)
	}
	var out strings.Builder
	section := func(name string, fail bool, body func()) {
		fmt.Fprintf(&out, "%s %s\n", mark, name)
		if fail {
			msg := "Error opening /var/log/audit/audit.log (Permission denied)"
			if name == "journal" || name == "unit" {
				msg = "sudo: journalctl: command not found"
			}
			fmt.Fprintf(&out, "%s\n%s rc 1\n", msg, mark)
			return
		}
		body()
	}
	section("journal", vm.NoLogs, func() {
		until := num(traceJournal.FindStringSubmatch(command)[1])
		var last *Event
		for i, e := range vm.Logs["journal"] {
			if !e.At.After(time.Unix(until, 0)) {
				last = &vm.Logs["journal"][i]
			}
		}
		if last != nil {
			fmt.Fprintf(&out, "%d.%06d desktop sshd[1]: an entry\n", last.At.Unix(), last.At.Nanosecond()/1000)
		}
		fmt.Fprintf(&out, "%s rc 0\n", mark)
	})
	section("unit", vm.NoLogs, func() {
		m := traceUnit.FindStringSubmatch(command)
		from, until := num(m[1]), upTo(m[2])
		for _, e := range vm.Logs["journal"] {
			var entry struct{ UNIT, MESSAGE string }
			if json.Unmarshal([]byte(e.Text), &entry) == nil && entry.UNIT == "auditd.service" && e.At.Unix() >= from && e.At.Unix() <= until {
				out.WriteString(entry.MESSAGE + "\n")
			}
		}
		fmt.Fprintf(&out, "%s rc 0\n", mark)
	})
	if !strings.Contains(command, "ausearch") {
		return Answer{out.String(), 0}
	}
	broken := vm.NoLogs || vm.TraceFault == "ausearch"
	none := func() { fmt.Fprintf(&out, "%s rc 1\n", mark) } // ausearch --raw prints nothing when none match
	section("audit", broken, func() {
		until := num(traceAudit.FindStringSubmatch(command)[1])
		if a := vm.Logs["auditd"]; len(a) > 0 && a[0].At.Unix() <= until {
			fmt.Fprintf(&out, "type=SYSCALL msg=audit(%d.123:1): arch=c000003e syscall=59\n%s rc 0\n", a[0].At.Unix(), mark)
			return
		}
		none()
	})
	section("traces", broken, func() {
		m := traceTraces.FindStringSubmatch(command)
		from, until := num(m[1]), upTo(m[2])
		n := 0
		for _, e := range vm.Logs["auditd"] {
			if e.At.Unix() >= from && e.At.Unix() <= until && (strings.HasPrefix(e.Text, "type=DAEMON_END ") || strings.HasPrefix(e.Text, "type=CONFIG_CHANGE ")) {
				out.WriteString(e.Text + "\n")
				n++
			}
		}
		if n == 0 {
			none()
			return
		}
		fmt.Fprintf(&out, "%s rc 0\n", mark)
	})
	return Answer{out.String(), 0}
}

func (vm *VM) serve(cfg *ssh.ServerConfig) {
	for {
		c, err := vm.l.Accept()
		if err != nil {
			return
		}
		go func() {
			conn, chans, reqs, err := ssh.NewServerConn(c, cfg)
			if err != nil {
				return
			}
			if vm.flood() == "channels" {
				for range 8 {
					go vm.pour("x", func(b []byte) error {
						_, _, err := conn.OpenChannel("flood", b)
						var refused *ssh.OpenChannelError
						if errors.As(err, &refused) {
							return nil
						}
						return err
					})
				}
			}
			go ssh.DiscardRequests(reqs)
			for nc := range chans {
				ch, reqs, err := nc.Accept()
				if err != nil {
					continue
				}
				go vm.session(ch, reqs)
			}
		}()
	}
}

// session answers one exec request with the answer set for its command, or "command not found".
func (vm *VM) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	for req := range reqs {
		if req.Type != "exec" {
			req.Reply(false, nil)
			continue
		}
		var cmd struct{ Command string }
		ssh.Unmarshal(req.Payload, &cmd)
		req.Reply(true, nil)
		vm.mu.Lock()
		hold := vm.Hold
		vm.mu.Unlock()
		if hold != nil {
			<-hold
		}
		switch write := func(w io.Writer) func([]byte) error { return func(b []byte) error { _, err := w.Write(b); return err } }; vm.flood() {
		case "stdout":
			vm.pour("----\ntype=SYSCALL flood\n", write(ch))
		case "line":
			vm.pour("x", write(ch))
		case "stderr":
			vm.pour("x\n", write(ch.Stderr()))
		case "channels":
			<-vm.over
		}
		vm.mu.Lock()
		vm.Ran = append(vm.Ran, cmd.Command)
		a, ok := vm.Answers[cmd.Command]
		if !ok {
			a, ok = vm.logAnswer(cmd.Command)
		}
		vm.mu.Unlock()
		if !ok {
			a = Answer{"sh: command not found\n", 127}
		}
		ch.Write([]byte(a.Out))
		status := make([]byte, 4)
		binary.BigEndian.PutUint32(status, a.Exit)
		ch.SendRequest("exit-status", false, status)
		return
	}
}
