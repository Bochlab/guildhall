package live_test

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The live stack's settings alone, with none of the host's environment, satisfy every variable compose.yaml requires:
// a live run never stops at interpolation. Not a live test: it only renders.
func TestTheLiveStackRenders(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("no docker")
	}
	config := cmp.Or(os.Getenv("DOCKER_CONFIG"), os.Getenv("HOME")+"/.docker") // Docker may keep Compose itself there
	env := append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "DOCKER_CONFIG=" + config, "LUDUS_URL=https://192.0.2.1:8080", "LUDUS_API_KEY=k", "LUDUS_CA_FILE=/workstation/ca.pem"}, stackEnv()...)
	image := "sha256:" + strings.Repeat("0", 64)
	run := "render-" + strings.ToLower(rand.Text())
	t.Cleanup(func() {
		dirs, _ := filepath.Glob("/dev/shm/" + run + "-*")
		for _, d := range dirs {
			os.RemoveAll(d)
		}
	})
	live := liveStack()
	live.env = env
	b := live.disposable(t, run, image)
	// Compose reads its own output again when the live suite brings up the test stack.
	cmd := live.command("-", "config", "-q")
	cmd.Stdin = bytes.NewReader(b)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cannot bring up the rendered stack: %v: %s", err, out)
	}
	// And it is one the test script can clean up: everything labelled, no volume.
	var stack struct {
		Services map[string]struct {
			Image       string
			Labels      map[string]string
			Build       any
			Pull        string `json:"pull_policy"`
			Environment map[string]string
			Volumes     []struct {
				Type, Target, Source string
				ReadOnly             bool `json:"read_only"`
			}
			Ports []struct {
				HostIP    string `json:"host_ip"`
				Published string
			}
		}
		Networks map[string]struct{ Labels map[string]string }
		Volumes  map[string]any
	}
	if err := json.Unmarshal(b, &stack); err != nil || len(stack.Services) == 0 || len(stack.Networks) == 0 || len(stack.Volumes) != 0 {
		t.Fatalf("invalid live stack, parse error %v", err)
	}
	for name, s := range stack.Services {
		if s.Labels["guildhall.test"] != run || s.Build != nil || name == "guildhall" && (s.Image != image || s.Pull != "never") {
			t.Errorf("service %s has unexpected labels or image settings", name)
		}
		for _, p := range s.Ports { // the live tests know them
			if p.HostIP != "127.0.0.1" || p.Published != "8080" && p.Published != "8444" {
				t.Errorf("service %s publishes %+v", name, p)
			}
		}
		hasCA := false
		for _, v := range s.Volumes {
			if v.Source == "/workstation/ca.pem" && v.Type == "bind" && v.ReadOnly && v.Target == s.Environment["LUDUS_CA_FILE"] {
				hasCA = true
			}
			if v.Type == "volume" {
				t.Errorf("service %s mounts a volume", name)
			}
		}
		if name == "guildhall" && !hasCA {
			t.Error("Guildhall cannot read the configured Ludus CA from a read-only mount")
		}
	}
	for name, n := range stack.Networks {
		if n.Labels["guildhall.test"] != run {
			t.Errorf("network %s has no label", name)
		}
	}
}

// Runs beside each other share no project, network, image tag or host port, and nothing of the workstation's gets in: not
// its environment, .env, override file or folders. Not a live test: it only renders.
func TestTheFakeStacksRenderApart(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("no docker")
	}
	const leak = "of-this-workstation"
	file, err := os.ReadFile("../../compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOCKER_CONFIG", cmp.Or(os.Getenv("DOCKER_CONFIG"), os.Getenv("HOME")+"/.docker")) // as above
	t.Setenv("HOME", t.TempDir())
	var dotenv strings.Builder
	for _, v := range regexp.MustCompile(`\$\{([A-Z0-9_]+)`).FindAllStringSubmatch(string(file), -1) {
		t.Setenv(v[1], leak)
		dotenv.WriteString(v[1] + "=" + leak + "\n")
	}
	t.Setenv("COMPOSE_FILE", leak)
	t.Setenv("COMPOSE_PROFILES", "postgres")
	dir := t.TempDir()
	for name, text := range map[string]string{
		"compose.yaml":          string(file),
		".env":                  dotenv.String() + "COMPOSE_PROFILES=postgres\n",
		"compose.override.yaml": "services: { guildhall: { hostname: " + leak + " } }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	seen := map[string]bool{}
	for _, run := range []string{"guildhall-AbC123", "guildhall-abc123"} { // as mktemp may name them
		s := fakeStack(run, "LUDUS_URL=https://192.0.2.1:8080")
		s.dir = dir
		b := s.disposable(t, run, "sha256:"+strings.Repeat("0", 64))
		if bytes.Contains(b, []byte(leak)) {
			t.Fatal("the stack has a setting of the workstation's")
		}
		// Compose reads it again to bring it up, and what it reads then is what counts.
		cmd := s.command("-", "config", "--format", "json")
		cmd.Stdin = bytes.NewReader(b)
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("cannot bring up the rendered stack: %v", err)
		}
		var got struct {
			Name     string
			Services map[string]struct {
				Labels      map[string]string
				Environment map[string]string
				Volumes     []struct{ Type, Target string }
				Ports       []struct {
					HostIP    string `json:"host_ip"`
					Target    int
					Published string
				}
			}
			Networks map[string]struct {
				Name     string
				External bool
				Labels   map[string]string
			}
			Volumes map[string]any
		}
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		app := got.Services["guildhall"]
		if len(got.Services) != 1 || len(got.Networks) != 1 || len(got.Volumes) != 0 || app.Labels["guildhall.test"] != run {
			t.Errorf("%s: %d services, %d networks, %d volumes, labels %v", run, len(got.Services), len(got.Networks), len(got.Volumes), app.Labels)
		}
		if !regexp.MustCompile("^[a-z0-9][a-z0-9_-]*$").MatchString(got.Name) {
			t.Errorf("%s: Compose takes no project %q", run, got.Name)
		}
		names := []string{"project " + got.Name, "tag " + runName(run)}
		for _, n := range got.Networks {
			names = append(names, "network "+n.Name)
			if n.External || n.Labels["guildhall.test"] != run {
				t.Errorf("%s: network %+v", run, n)
			}
		}
		for _, name := range names {
			if seen[name] {
				t.Errorf("two runs have the %s", name)
			}
			seen[name] = true
		}
		if len(app.Volumes) != 1 || app.Volumes[0].Type != "tmpfs" || app.Volumes[0].Target != "/data" {
			t.Errorf("%s mounts %+v", run, app.Volumes)
		}
		var targets []int
		for _, p := range app.Ports {
			targets = append(targets, p.Target)
			if p.HostIP != "127.0.0.1" || p.Published != "" {
				t.Errorf("%s publishes %+v, not a loopback port of Docker's choosing", run, p)
			}
		}
		if slices.Sort(targets); !slices.Equal(targets, []int{8080, 8444}) {
			t.Errorf("%s publishes %v", run, targets)
		}
		if v, ok := app.Environment["HTTPS_PROXY"]; !ok || v != "" || app.Environment["LUDUS_URL"] != "https://192.0.2.1:8080" {
			t.Errorf("%s: a proxy of Docker's config can get in, or the fake Ludus is not set", run)
		}
	}
}
