// Package live_test is the live suite: it runs the Compose stack against a real
// Ludus 2.3.11 with throwaway test Ranges. It never runs in CI. Run it with the
// Guildhall Ludus admin user's key, against a Ludus no other Guildhall uses, as one
// WireGuard identity serves one Guildhall. Set the connection and certificate as in docs/dev/testing.md.
//
//	GUILDHALL_LIVE=1 scripts/test.sh run go test -count=1 ./internal/live -v -timeout 90m
//
// TestContentFolderLive needs only Debian 13; TestCoursesLive needs Kali and
// Windows Server 2022.
// TestLiveEnvironment only reads, and has an opt-in of its own.
package live_test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/masterzen/winrm"
	"golang.org/x/crypto/ssh"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/Bochlab/guildhall/internal/ludus"
)

// stack is one Compose project of this checkout.
type stack struct {
	project, dir string   // dir holds its compose.yaml
	env          []string // of its docker commands
	fake         bool     // for the fake Ludus: nothing of this workstation's, and host ports that Docker chooses
}

// liveStack is the one for a real Ludus, with the caller's settings and env on top. Its name and ports are fixed: only one
// Guildhall may use that Ludus.
func liveStack(env ...string) stack {
	return stack{project: "guildhall-live", dir: "../..", env: slices.Concat(os.Environ(), stackEnv(), env)}
}

// fakeStack is the one of a run against the fake Ludus. It has settings and what Docker's own client needs, and no more.
func fakeStack(run string, settings ...string) stack {
	env := slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return !strings.HasPrefix(name, "DOCKER_") && !slices.Contains([]string{"PATH", "HOME", "TMPDIR", "XDG_RUNTIME_DIR", "SSH_AUTH_SOCK"}, name)
	})
	return stack{project: "guildhall-" + runName(run), dir: "../..", env: append(env, settings...), fake: true}
}

// runName is the run's name for a Compose project and an image tag. A project takes lower case only, and two runs may
// differ in case alone, so it is a hash.
func runName(run string) string {
	sum := sha256.Sum256([]byte(run))
	return "test-" + hex.EncodeToString(sum[:8])
}

// command is docker compose on the stack. An empty file is the checkout's own.
func (s stack) command(file string, args ...string) *exec.Cmd {
	all := []string{"compose", "-p", s.project}
	if s.fake { // naming both files keeps .env and an override file out
		all = append(all, "--env-file", os.DevNull)
		file = cmp.Or(file, "compose.yaml")
	}
	if file != "" {
		all = append(all, "-f", file)
	}
	cmd := exec.Command("docker", append(all, args...)...)
	cmd.Dir, cmd.Env = s.dir, s.env
	return cmd
}

// client uses the same trust settings as the read-only check.
func client(t *testing.T) *ludus.Client {
	lc, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	return lc
}

func connect() (*ludus.Client, error) {
	return liveClient(context.Background(), os.Getenv)
}

func liveClient(ctx context.Context, getenv func(string) string) (*ludus.Client, error) {
	cfg := ludus.Config{URL: getenv("LUDUS_URL"), APIKey: getenv("LUDUS_API_KEY"),
		CAFile: getenv("LUDUS_CA_FILE"), Fingerprint: getenv("LUDUS_TLS_FINGERPRINT")}
	var missing []string
	if cfg.URL == "" {
		missing = append(missing, "LUDUS_URL")
	}
	if cfg.APIKey == "" {
		missing = append(missing, "LUDUS_API_KEY")
	}
	if cfg.CAFile == "" && cfg.Fingerprint == "" {
		missing = append(missing, "LUDUS_TLS_FINGERPRINT or LUDUS_CA_FILE")
	}
	switch {
	case len(missing) > 0:
		return nil, fmt.Errorf("not set: %s", strings.Join(missing, ", "))
	case strings.ContainsAny(cfg.APIKey, " \t\r\n"):
		return nil, errors.New("LUDUS_API_KEY must be one line without spaces")
	}
	lc, err := ludus.New(ctx, cfg, nil, nil)
	var file *fs.PathError
	if errors.As(err, &file) {
		return nil, fmt.Errorf("LUDUS_CA_FILE cannot be read: %w", file.Err)
	} else if err != nil {
		return nil, err
	}
	return lc, nil
}

func call(lc *ludus.Client, method, path string, in, out any) error {
	body := bytes.NewReader(nil)
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return lc.Do(ctx, method, path, "application/json", body, out)
}

// Keep the caller's certificate settings, even when the server has changed since the check.
func stackEnv() []string { return []string{"GUILDHALL_URL=" + base} }

// login sets up the first Admin from the setup token in Guildhall's setup file and returns its session cookie.
func login(t *testing.T) string { return liveStack().login(t, http.DefaultClient) }

func (s stack) login(t *testing.T, c *http.Client) string {
	out, err := s.command("", "exec", "-T", "guildhall", "/guildhall", "setup-token").Output()
	if err != nil {
		t.Fatalf("setup-token: %v", err)
	}
	return signUpWith(t, c, strings.TrimSpace(string(out)))
}

func signUp(t *testing.T, token string) string { return signUpWith(t, http.DefaultClient, token) }

func signUpWith(t *testing.T, c *http.Client, token string) string {
	creds := map[string]string{"token": token, "email": "live@guildhall.test", "password": "live-" + rand.Text()}
	for _, path := range []string{"/api/setup", "/api/login"} {
		b, _ := json.Marshal(creds)
		res, err := c.Post(base+path, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode/100 != 2 {
			t.Fatalf("%s answers %d", path, res.StatusCode)
		}
		for _, c := range res.Cookies() {
			if c.Name == "__Host-Http-guildhall_session" {
				return c.Name + "=" + c.Value
			}
		}
	}
	t.Fatal("no session cookie")
	return ""
}

// Guildhall's address and its publisher site's, as Guildhall itself knows them.
const (
	base = "http://localhost:8080"
	site = "http://localhost:8444"
)

func compose(t *testing.T, args ...string) { composeEnv(t, nil, args...) }

// composeEnv runs docker compose on the live stack, with env added to its settings.
func composeEnv(t *testing.T, env []string, args ...string) { liveStack(env...).compose(t, args...) }

func (s stack) compose(t *testing.T, args ...string) {
	cmd := s.command("-", args...)
	cmd.Stdin = bytes.NewReader(s.disposable(t, testRun(t), built(t)))
	if out, err := cmd.CombinedOutput(); err != nil {
		logs, _ := s.command("", "logs", "--tail", "50").CombinedOutput()
		t.Fatalf("docker compose %v: %v\n%s\n%s", args, err, out, logs)
	}
}

var image string // of this checkout, once built

// built is the ID of this checkout's image. Its tag is the run's own, so no run takes the image of another.
func built(t *testing.T) string {
	if image == "" {
		cmd := exec.Command("docker", "build", "-q", "--label", "guildhall.test="+testRun(t), ".")
		cmd.Dir = "../.."
		var errs strings.Builder
		cmd.Stderr = &errs
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("docker build: %v\n%s", err, errs.String())
		}
		image = strings.TrimSpace(string(out))
		if out, err := exec.Command("docker", "tag", image, "guildhall:"+runName(testRun(t))).CombinedOutput(); err != nil {
			t.Fatalf("docker tag: %v\n%s", err, out)
		}
	}
	return image
}

// testRun is the run whose label every container, network and image here carries.
func testRun(t *testing.T) string {
	run := os.Getenv("GUILDHALL_TEST_RUN")
	if run == "" {
		t.Fatal("run the live suite through scripts/test.sh run, which cleans up after it")
	}
	return run
}

// disposable renders the checkout's compose.yaml with every service and network labelled for run, image as Guildhall's, and
// no named volume: one that a single service mounts becomes a tmpfs, a shared one a fresh folder in /dev/shm.
// The fake's has no folder of this workstation's either, and leaves the host ports to Docker.
func (s stack) disposable(t *testing.T, run, image string) []byte {
	t.Helper()
	b, err := s.command("", "config", "--format", "json").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Logf("%s", ee.Stderr)
		}
		t.Fatalf("docker compose config: %v", err)
	}
	var stack map[string]any
	if err := json.Unmarshal(b, &stack); err != nil {
		t.Fatal(err)
	}
	label := map[string]any{"guildhall.test": run}
	services, _ := stack["services"].(map[string]any)
	if s.fake {
		for _, v := range services {
			v := v.(map[string]any)
			vs, _ := v["volumes"].([]any)
			v["volumes"] = slices.DeleteFunc(vs, func(m any) bool { return m.(map[string]any)["type"] == "bind" })
		}
	}
	users := map[any]int{}
	mounts := func(f func(m map[string]any)) {
		for _, s := range services {
			vs, _ := s.(map[string]any)["volumes"].([]any)
			for _, v := range vs {
				if m := v.(map[string]any); m["type"] == "volume" {
					f(m)
				}
			}
		}
	}
	mounts(func(m map[string]any) { users[m["source"]]++ })
	made := map[any]bool{}
	mounts(func(m map[string]any) {
		name := m["source"]
		delete(m, "volume")
		if users[name] == 1 {
			m["type"], m["tmpfs"] = "tmpfs", map[string]any{"mode": 0o1777} // each image has a user of its own
			delete(m, "source")
			return
		}
		top := "/dev/shm/" + run + "-volumes" // scripts/test.sh deletes it with the run; only we may enter it
		dir := filepath.Join(top, name.(string))
		if !made[name] {
			made[name] = true
			if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(top, 0o700), os.Mkdir(dir, 0o700), os.Chmod(dir, 0o777)); err != nil {
				t.Fatal(err)
			}
		}
		m["type"], m["source"] = "bind", dir
	})
	delete(stack, "volumes")
	for name, v := range services {
		fake, s := s.fake, v.(map[string]any)
		s["labels"] = label
		ports, _ := s["ports"].([]any)
		for _, p := range ports {
			p := p.(map[string]any)
			p["host_ip"] = "127.0.0.1" // a server for tests is not for the LAN, where another may hold the port
			if fake {
				delete(p, "published")
			}
		}
		if name == "guildhall" {
			s["image"], s["pull_policy"] = image, "never"
			// Compose omits the disabled profile but keeps its optional dependency.
			if services["postgres"] == nil {
				deps, _ := s["depends_on"].(map[string]any)
				delete(deps, "postgres")
			}
			// A CA path on the workstation is not a path in the container.
			settings := s["environment"].(map[string]any)
			if fake { // Compose adds the proxies of Docker's own config file, unless the service has the names
				for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "FTP_PROXY", "ALL_PROXY", "NO_PROXY"} {
					settings[name], settings[strings.ToLower(name)] = "", ""
				}
			}
			if ca, _ := settings["LUDUS_CA_FILE"].(string); ca != "" {
				if !filepath.IsAbs(ca) {
					t.Fatal("LUDUS_CA_FILE must be an absolute path")
				}
				const target = "/ludus-ca.pem"
				settings["LUDUS_CA_FILE"] = target
				volumes, _ := s["volumes"].([]any)
				s["volumes"] = append(volumes, map[string]any{"type": "bind", "source": ca, "target": target, "read_only": true})
			}
		}
	}
	networks, _ := stack["networks"].(map[string]any)
	for name, n := range networks {
		m, _ := n.(map[string]any)
		if m == nil {
			m = map[string]any{}
			networks[name] = m
		}
		m["labels"] = label
	}
	b, err = json.Marshal(stack)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// inRange returns a dialer into the Range of the VM at host: a WireGuard client in this process, as the Ludus user who
// owns the Range, the way a Trainee's own one reaches it. Guildhall's identity belongs to the stack under test alone.
func inRange(host string) (func(ctx context.Context, network, addr string) (net.Conn, error), func(), error) {
	lc, err := connect()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ranges, err := lc.AllRanges(ctx)
	if err != nil {
		return nil, nil, err
	}
	i := slices.IndexFunc(ranges, func(r ludus.Range) bool { return strings.HasPrefix(host, fmt.Sprintf("10.%d.", r.RangeNumber)) })
	if i < 0 {
		return nil, nil, fmt.Errorf("no Range holds %s", host)
	}
	users, err := lc.RangeUsers(ctx, ranges[i].RangeID)
	if err != nil {
		return nil, nil, err
	}
	me, err := lc.Self(ctx)
	if err != nil {
		return nil, nil, err
	}
	i = slices.IndexFunc(users, func(u ludus.RangeUser) bool { return u.UserID != me.UserID })
	if i < 0 {
		return nil, nil, fmt.Errorf("only Guildhall reaches %s", host)
	}
	owner := users[i].UserID
	conf, err := lc.WireGuard(ctx, owner)
	if err != nil {
		return nil, nil, err
	}
	v := map[string]string{}
	for l := range strings.Lines(conf) {
		k, x, _ := strings.Cut(l, "=")
		v[strings.TrimSpace(k)] = strings.TrimSpace(x)
	}
	key := func(name string) string {
		b, _ := base64.StdEncoding.DecodeString(v[name])
		return hex.EncodeToString(b)
	}
	addr, err := netip.ParsePrefix(v["Address"])
	if err != nil {
		return nil, nil, errors.New("the WireGuard config has no usable Address")
	}
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{addr.Addr()}, nil, device.DefaultMTU)
	if err != nil {
		return nil, nil, err
	}
	dev := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	if dev.IpcSet(fmt.Sprintf("private_key=%s\npublic_key=%s\nendpoint=%s\nallowed_ip=10.0.0.0/8\n", key("PrivateKey"), key("PublicKey"), v["Endpoint"])) != nil || dev.Up() != nil {
		dev.Close()
		return nil, nil, errors.New("WireGuard refused the config")
	}
	return stack.DialContext, dev.Close, nil
}

// probe runs script over SSH on the VM at host as user, whose password is the same (Ludus's debian:debian and
// kali:kali template logins).
func probe(t *testing.T, host, user, script string) string {
	t.Helper()
	out, err := tryProbe(host, user, script)
	if err != nil {
		t.Fatalf("SSH to %s: %v\n%s", host, err, out)
	}
	return out
}

// tryProbe is probe that hands back a failure instead of failing the test.
func tryProbe(host, user, script string) (string, error) {
	dial, done, err := inRange(host)
	if err != nil {
		return "", err
	}
	defer done()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := dial(ctx, "tcp", host+":22")
	if err != nil {
		return "", err
	}
	defer c.Close()
	sc, chans, reqs, err := ssh.NewClientConn(c, host, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.Password(user)}, HostKeyCallback: ssh.InsecureIgnoreHostKey()})
	if err != nil {
		return "", err
	}
	s, err := ssh.NewClient(sc, chans, reqs).NewSession()
	if err != nil {
		return "", err
	}
	out, err := s.CombinedOutput(script)
	return string(out), err
}

// winRM runs PowerShell on the Windows VM at host as the template's localuser, over WinRM on HTTPS (the only listener
// its firewall lets in): a Trainee's work on the VM. It returns what the script printed.
func winRM(t *testing.T, host, script string) string {
	t.Helper()
	dial, done, err := inRange(host)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	params := *winrm.DefaultParameters
	params.TransportDecorator = func() winrm.Transporter {
		return winrm.NewClientNTLMWithDial(func(network, addr string) (net.Conn, error) { return dial(t.Context(), network, addr) })
	}
	c, err := winrm.NewClientWithParameters(winrm.NewEndpoint(host, 5986, true, true, nil, nil, nil, 2*time.Minute), "localuser", "password", &params)
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code, err := c.RunWithContext(t.Context(), winrm.Powershell(script), &out, &errs); err != nil || code != 0 {
		t.Fatalf("WinRM on %s: %v, exit %d\n%s%s", host, err, code, out.String(), errs.String())
	}
	return out.String()
}

type rangeInfo struct {
	RangeNumber int    `json:"rangeNumber"`
	RangeState  string `json:"rangeState"`
}
