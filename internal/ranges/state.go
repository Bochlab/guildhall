package ranges

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/masterzen/winrm"
	"golang.org/x/crypto/ssh"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/tunnel"
)

// graderUser is the account the grader role makes on every VM a Range Unit's Checks name.
const graderUser = "guildhallgrader"

const (
	stateTimeout = 30 * time.Second // per state Check; they run at once, inside the minute for a job
	maxStdout    = 64 << 10         // what a command's output is compared on
	maxFound     = 2000             // what staff are shown of it
	maxPerVM     = 2                // log reads one grading runs on one VM at once
)

// Why a state Check failed without being compared.
const (
	reasonNoGrader = "This Range has no grader account: its Range Unit had no Check on a VM when it was launched. Destroy it and launch the Range Unit again."
	reasonOff      = "The VM %s is powered off. Power on your Range and Submit again."
	reasonNoVM     = "The VM %s is not in this Range: it was launched from an older Range design version. Destroy it and launch the Range Unit again."
	reasonNoReach  = "Guildhall could not reach the VM %s. Check that your Range is deployed and running, then Submit again."
	reasonSlow     = "The command on the VM %s did not finish within 30 seconds."
	reasonTooMuch  = "The VM %s answered with more than Guildhall reads, so Guildhall stopped reading."
	reasonNoRun    = "Guildhall could not run this Check on the VM %s."
	reasonNotRun   = "Guildhall did not run this Check."
)

// Tunnel is Guildhall's way into Ranges, for the grader and the remote desktop (internal/tunnel).
type Tunnel interface {
	Dial(ctx context.Context, network, addr string) (net.Conn, error)
	// Check is nil when the tunnel itself works at this moment, whatever a Range does.
	Check(ctx context.Context) error
	Status() tunnel.Status
}

// answersWithin bounds the question whether the tunnel works, where a slow answer counts as none.
const answersWithin = 3 * time.Second

// errUnreachable marks a failure to open a connection to a VM through the tunnel.
var errUnreachable = errors.New("unreachable")

// stateRun is how a state Check's command ran, or whether an events Check's log matched (Matched); Reason says
// why it could not.
type stateRun struct {
	Exit          int
	Stdout, Found string
	Reason        string
	Matched       bool
	// Interrupted is what interrupted the logging on an events Check's VM in the window; InterruptReason fails a
	// Check that must not match there: the logging was interrupted, or Guildhall could not tell.
	Interrupted     []string
	InterruptReason string
	// err is what kept Guildhall from running it, which may be the tunnel's doing and not the VM's.
	err error
}

// errUnreadable is why a Check failed whose reading ended in a panic, which is logged.
var errUnreadable = errors.New("Guildhall could not read what the VM answered")

// safely runs f, which reads what a VM answered: a panic over it is errUnreadable, and not Guildhall's end.
func safely(ctx context.Context, f func()) error {
	if err := jobs.Safely(ctx, func(context.Context) error { f(); return nil }); err != nil {
		slog.Error("reading a VM's answer panicked", "err", err)
		return errUnreadable
	}
	return nil
}

// newFlag makes a seeded flag Check's flag for one Range.
func newFlag() string { return "guildhall-" + strings.ToLower(rand.Text()) }

// graderSecret is what the credentials of one Range's grader accounts are worked out from. Neither it nor they are
// stored: a copy of the database opens no VM.
type graderSecret []byte

// graderSecret is rg's: another for every Range, and nobody's to work out without Guildhall's key file.
func (r *Ranges) graderSecret(rg db.Range) graderSecret {
	return graderSecret(r.cfg.Secret).derive("grader\x00" + rg.LudusRangeID + "\x00" + rg.LudusMarker)
}

func (s graderSecret) derive(what string) []byte {
	m := hmac.New(sha256.New, s)
	m.Write([]byte(what))
	return m.Sum(nil)
}

// signer is the grader's SSH key, the same on every Linux VM of the Range, which hold its public half.
func (s graderSecret) signer() (ssh.Signer, error) {
	return ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(s.derive("ssh")))
}

// publicKey is the authorized_keys line the grader role installs.
func (s graderSecret) publicKey() (string, error) {
	k, err := s.signer()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k.PublicKey()))), nil
}

// password is the grader's on Windows VM vm, and no other VM's: a Trainee who administers one can read what it keeps of
// it, which must not open the next. The controllers of one domain share its account, and so its password. It meets
// Windows' default complexity rule (upper and lower case, digits, a symbol).
func (s graderSecret) password(vm api.VM) string {
	of := "vm\x00" + vm.Name
	if vm.Controls != "" {
		of = "domain\x00" + vm.Controls
	}
	return "Guildhall-7" + base32.StdEncoding.EncodeToString(s.derive(of))[:26]
}

// gradeTarget is the Range a grading reads: its ID and number in Ludus, the grader's credential there, and how to
// reach its VMs. The evaluator reads a Range only through it.
type gradeTarget struct {
	rangeID string // what a VM name's {{ range_id }} stands for
	number  int32  // Ludus addresses a VM as 10.<number>.<vlan>.<ip_last_octet>
	// addrs are VMs' addresses by their name in the Course file, where guildhall check was given them.
	addrs  map[string]string
	secret graderSecret
	// dial opens a connection to an address in the Range: through the tunnel, or the author's own network.
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

// gradeTarget is how Guildhall grades rg, a Range it launched.
func (r *Ranges) gradeTarget(rg db.Range) gradeTarget {
	return gradeTarget{rangeID: rg.LudusRangeID, number: rg.Number.Int32, secret: r.graderSecret(rg), dial: r.cfg.Tunnel.Dial}
}

// connect opens a connection to addr in the Range; a failure is errUnreachable.
func (t gradeTarget) connect(ctx context.Context, network, addr string) (net.Conn, error) {
	c, err := t.dial(ctx, network, addr)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errUnreachable, err)
	}
	return c, nil
}

// Tunnel is the way into Ranges, for the remote desktop.
func (r *Ranges) Tunnel() Tunnel { return r.cfg.Tunnel }

// answers reports whether the tunnel works now.
func (r *Ranges) answers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, answersWithin)
	defer cancel()
	return r.cfg.Tunnel.Check(ctx) == nil
}

// Unreached is a VM that did not answer the grader while the tunnel worked.
type Unreached struct {
	Range string // its ID in Ludus
	At    time.Time
}

// Unreached is the last Range the grader could not reach although the tunnel worked, if that was in the last hour and
// the grader has not reached it since.
func (r *Ranges) Unreached() (Unreached, bool) {
	u := r.unreached.Load()
	if u == nil || time.Since(u.At) > time.Hour {
		return Unreached{}, false
	}
	return *u, true
}

// onVM: the Check is graded on its VM.
func onVM(k api.Check) bool { return k.Kind == "state" || k.Kind == "events" }

// states runs every state and events Check of u on its VM in rg at once, by Check key; events Checks read the
// window w. gone: the Range was destroyed.
func (r *Ranges) states(ctx context.Context, u api.CourseUnit, rg db.Range, w window, gone bool) (map[string]stateRun, error) {
	out := map[string]stateRun{}
	if !slices.ContainsFunc(u.Checks, onVM) {
		return out, nil
	}
	var reason string
	var vms []api.VM
	var live []ludus.VM // nil when Ludus did not answer: then Guildhall just tries
	switch {
	case gone:
		reason = reasonGone
	case !rg.Grader:
		reason = reasonNoGrader
	default:
		q := db.New(r.pool)
		b, err := q.GetBlueprint(ctx, rg.BlueprintID)
		if err != nil {
			return nil, err
		}
		if vms, _, err = catalog.Network(b.RangeConfig, nil); err != nil {
			return nil, err
		}
		owner, err := q.GetPerson(ctx, rg.PersonID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if lr, err := r.ludus.GetRange(ctx, owner.LudusUserID.String, rg.LudusRangeID); err == nil {
			live = lr.VMs
		}
	}
	if reason != "" {
		for _, k := range u.Checks {
			if onVM(k) {
				out[k.Key] = stateRun{Reason: reason}
			}
		}
		return out, nil
	}
	return runChecks(ctx, u, r.gradeTarget(rg), w, vms, live), nil
}

// runChecks runs every state and events Check of u on its VM in tg at once, by Check key; events Checks read the
// window w. vms are the Range's VMs as its config names them; live, those Ludus says are there (nil: unknown).
func runChecks(ctx context.Context, u api.CourseUnit, tg gradeTarget, w window, vms []api.VM, live []ludus.VM) map[string]stateRun {
	out := map[string]stateRun{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	// Each VM is asked to read at most maxPerVM logs at once, so many events Checks never pile onto one VM.
	slots := map[string]chan struct{}{}
	slot := func(vm string) chan struct{} {
		if slots[vm] == nil {
			slots[vm] = make(chan struct{}, maxPerVM)
		}
		return slots[vm]
	}
	// The log reads share one 90 seconds, however many wait for a turn on their VM.
	logCtx, cancel := context.WithTimeout(ctx, eventsTimeout)
	defer cancel()
	run := func(vm string, f func(), failed func(error)) {
		s := slot(vm)
		wg.Go(func() {
			s <- struct{}{}
			defer func() { <-s }()
			if err := safely(ctx, f); err != nil {
				mu.Lock()
				defer mu.Unlock()
				failed(err)
			}
		})
	}
	// The logging on each VM an events Check reads is checked once for interruptions, and each log once for all
	// the events Checks that read it alike: same VM, source, and event ID.
	sources := map[string][]string{}
	type logKey struct {
		vm, source string
		id         int
	}
	var logs []logKey
	reads := map[logKey][]api.Check{}
	for _, k := range u.Checks {
		if k.Kind == "events" {
			sources[k.VM] = append(sources[k.VM], k.Source)
			lk := logKey{k.VM, k.Source, k.EventID}
			if reads[lk] == nil {
				logs = append(logs, lk)
			}
			reads[lk] = append(reads[lk], k)
		}
	}
	traces := map[string]logTraces{}
	for vm, src := range sources {
		run(vm, func() {
			t := tg.interruptions(logCtx, vm, src, w, vms, live)
			mu.Lock()
			traces[vm] = t
			mu.Unlock()
		}, func(err error) { traces[vm] = logTraces{reason: err.Error(), err: err} })
	}
	for _, lk := range logs {
		run(lk.vm, func() {
			runs := tg.events(logCtx, reads[lk], w, vms, live)
			mu.Lock()
			maps.Copy(out, runs)
			mu.Unlock()
		}, func(err error) {
			for _, k := range reads[lk] {
				out[k.Key] = stateRun{Reason: err.Error(), err: err}
			}
		})
	}
	for _, k := range u.Checks {
		if k.Kind != "state" {
			continue
		}
		wg.Go(func() { // a state Check's command is the Instructor's own, and each has its 30 seconds
			var sr stateRun
			if err := safely(ctx, func() { sr = tg.state(ctx, k, vms, live) }); err != nil {
				sr = stateRun{Reason: err.Error(), err: err}
			}
			mu.Lock()
			out[k.Key] = sr
			mu.Unlock()
		})
	}
	wg.Wait()
	for _, k := range u.Checks {
		if t, ok := traces[k.VM]; ok && k.Kind == "events" {
			run := out[k.Key]
			run.Interrupted, run.InterruptReason, run.err = t.found, t.reason, cmp.Or(run.err, t.err)
			out[k.Key] = run
		}
	}
	return out
}

// checkVM finds k's VM in tg: the VM, its name in the Range, and its address, or why it cannot be graded. off: Ludus
// says the VM is powered off, which can lag the truth just after a snapshot or a power change, so Guildhall still
// tries the VM and says it is off only when it does not answer.
func checkVM(k api.Check, tg gradeTarget, vms []api.VM, live []ludus.VM) (vm api.VM, name, ip, reason string, off bool) {
	i := slices.IndexFunc(vms, func(vm api.VM) bool { return vm.Name == k.VM && !vm.Router })
	if i < 0 {
		return vm, "", "", fmt.Sprintf(reasonNoVM, k.VM), false
	}
	vm = vms[i]
	name = rangeIDVar.ReplaceAllString(vm.Name, tg.rangeID)
	off = slices.ContainsFunc(live, func(l ludus.VM) bool { return l.Name == name && !l.PoweredOn })
	if ip, ok := tg.addrs[vm.Name]; ok {
		return vm, name, ip, "", off
	}
	// Ludus addresses a VM as 10.<Range number>.<vlan>.<ip_last_octet>.
	return vm, name, fmt.Sprintf("10.%d.%d.%d", tg.number, vm.VLAN, vm.IPLastOctet), "", off
}

// unanswered: err is the VM not answering, which on a VM Ludus says is off is its being off.
func unanswered(ctx context.Context, err error) bool {
	return errors.Is(err, errUnreachable) || errors.Is(ctx.Err(), context.DeadlineExceeded)
}

// state runs one state Check's command on its VM as the grader account.
func (tg gradeTarget) state(ctx context.Context, k api.Check, vms []api.VM, live []ludus.VM) stateRun {
	vm, name, ip, reason, off := checkVM(k, tg, vms, live)
	if reason != "" {
		return stateRun{Reason: reason}
	}
	ctx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()
	var exit int
	var stdout, stderr string
	var err error
	if vm.Windows {
		exit, stdout, stderr, err = tg.runWinRM(ctx, vm, ip, k.Command)
	} else {
		exit, stdout, stderr, err = tg.runSSH(ctx, ip, k.Command)
	}
	if err != nil {
		// The Trainee gets a plain reason; staff see the error itself as what was found.
		reason := reasonNoRun
		switch {
		case off && unanswered(ctx, err):
			reason = reasonOff
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			reason = reasonSlow
		case errors.Is(err, errUnreachable):
			reason = reasonNoReach
		case errors.Is(err, errTooMuch):
			reason = reasonTooMuch
		}
		return stateRun{Reason: fmt.Sprintf(reason, name), Found: clip("error: " + err.Error()), err: err}
	}
	// jsonb takes no NUL character, so a command that prints one must not make the Attempt ungradeable.
	stdout = strings.ReplaceAll(stdout, "\x00", "")
	return stateRun{Exit: exit, Stdout: stdout, Found: clip(fmt.Sprintf("exit %d\n%s", exit, strings.TrimRightFunc(stdout+stderr, unicode.IsSpace)))}
}

// clip cuts what staff are shown of a command's output to maxFound bytes.
func clip(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "?")
	if len(s) > maxFound {
		s = strings.ToValidUTF8(s[:maxFound], "") + "..."
	}
	return s
}

// runSSH runs command on a Linux VM over SSH with the grader's key.
func (tg gradeTarget) runSSH(ctx context.Context, ip, command string) (exit int, stdout, stderr string, err error) {
	var out, errOut capped
	exit, err = tg.streamSSH(ctx, ip, command, &out, &errOut)
	return exit, out.String(), errOut.String(), err
}

// streamSSH runs command on a Linux VM over SSH with the grader's key, writing what it prints to stdout and stderr.
func (tg gradeTarget) streamSSH(ctx context.Context, ip, command string, stdout, stderr io.Writer) (exit int, err error) {
	signer, err := tg.secret.signer()
	if err != nil {
		return 0, err
	}
	addr := net.JoinHostPort(ip, "22")
	c, err := tg.connect(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	conn := &boundedConn{Conn: c, left: maxConn}
	defer conn.Close()
	defer func() {
		if conn.tooMuch() {
			exit, err = 0, errTooMuch
		}
	}()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, &ssh.ClientConfig{
		User: graderUser, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		// Each VM makes its own host key at deploy and Guildhall cannot learn it first; the tunnel and the router's grant are the trust.
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		return 0, err
	}
	client := ssh.NewClient(cc, chans, reqs)
	defer client.Close()
	s, err := client.NewSession()
	if err != nil {
		return 0, err
	}
	defer s.Close()
	s.Stdout, s.Stderr = stdout, stderr
	err = s.Run(command)
	var ee *ssh.ExitError
	if errors.As(err, &ee) {
		return ee.ExitStatus(), nil
	}
	return 0, err
}

// runWinRM runs command as PowerShell on a Windows VM over WinRM, NTLM over HTTPS on 5986, the only listener a Ludus
// Windows VM lets through its firewall. PowerShell's exit code is 0 or 1.
func (tg gradeTarget) runWinRM(ctx context.Context, vm api.VM, ip, command string) (exit int, stdout, stderr string, err error) {
	var out, errOut capped
	exit, err = tg.streamWinRM(ctx, vm, ip, command, stateTimeout, &out, &errOut)
	return exit, out.String(), errOut.String(), err
}

// streamWinRM runs command as PowerShell on a Windows VM over WinRM, writing what it prints to stdout and stderr;
// one WinRM request may take up to timeout.
func (tg gradeTarget) streamWinRM(ctx context.Context, vm api.VM, ip, command string, timeout time.Duration, stdout, stderr io.Writer) (exit int, err error) {
	relay, stop := newWinRMRelay(ctx, net.JoinHostPort(ip, "5986"), tg.connect)
	defer stop()
	defer func() {
		if e := relay.failure(); e != nil && err != nil {
			err = e
		}
	}()
	ep := winrm.NewEndpoint(ip, 5986, false, false, nil, nil, nil, timeout+5*time.Second) // plain HTTP, to the relay; ctx ends it first, and says so
	params := *winrm.DefaultParameters
	params.TransportDecorator = func() winrm.Transporter {
		return boundedTransport{winrm.NewClientNTLMWithDial(func(string, string) (net.Conn, error) { return relay.dial() }), relay}
	}
	c, err := winrm.NewClientWithParameters(ep, graderUser, tg.secret.password(vm), &params)
	if err != nil {
		return 0, err
	}
	return c.RunWithContext(ctx, winrm.Powershell(command), stdout, stderr)
}

// capped keeps the first maxStdout bytes written to it and drops the rest. Its buffer is not embedded: an embedded
// bytes.Buffer brings ReadFrom, which io.Copy (the SSH session's) calls instead of Write, past the cap.
type capped struct{ b bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	if room := maxStdout - c.b.Len(); room > 0 {
		c.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (c *capped) String() string { return c.b.String() }
