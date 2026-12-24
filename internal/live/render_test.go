package live_test

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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
	b := disposable(t, run, image, env)
	// Compose reads its own output again when the live suite brings up the test stack.
	cmd := exec.Command("docker", "compose", "-p", project, "-f", "-", "config", "-q")
	cmd.Env, cmd.Stdin = env, bytes.NewReader(b)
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
