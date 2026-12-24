package deploy_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// proxmoxHost runs proxmox.sh among stand-ins for the commands of a Proxmox VE host, and gives back what it said and the
// commands it ran. guest is the shell code that answers for `pct exec`; have is the templates the host has.
func proxmoxHost(t *testing.T, have, guest, sum string, args ...string) (said, ran string, err error) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "ran")
	archive := filepath.Join(dir, "guildhall_linux_amd64.tar.gz")
	os.WriteFile(archive, []byte("a release"), 0o600)
	if sum == "" {
		sum = fmt.Sprintf("%x", sha256.Sum256([]byte("a release")))
	}
	os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(sum+"  guildhall_linux_amd64.tar.gz\n"), 0o600)
	bin := filepath.Join(dir, "bin")
	os.Mkdir(bin, 0o700)
	for name, script := range map[string]string{
		"id":    "echo 0",
		"pvesh": "echo 105",
		"pvesm": "echo Name Type Status; echo local dir active",
		"pveam": `case $1 in
list) printf '` + have + `' ;;
available) printf 'system debian-13-standard_13.6-1_amd64.tar.zst amd64\nsystem debian-13-standard_13.6-1_arm64.tar.zst arm64\n' ;;
esac`,
		"pct": `[ "$1" != exec ] || { shift 3; case $* in mktemp*) echo /root/.guildhall-stage.abcdefgh ;; esac; ` + guest + "\n}",
	} {
		os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/bash\necho \"${0##*/} $*\" >>"+log+"\n"+script+"\n"), 0o700)
	}
	cmd := exec.Command("bash", append([]string{"deploy/proxmox.sh", archive}, args...)...)
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
	out, err := cmd.CombinedOutput()
	b, _ := os.ReadFile(log)
	return string(out), string(b), err
}

func TestTheProxmoxScriptTakesTheTemplateForItsProcessor(t *testing.T) {
	const name = "debian-13-standard_13.6-1_amd64.tar.zst"
	arm := `local:vztmpl/debian-13-standard_13.6-1_arm64.tar.zst 120MB\n`
	for what, have := range map[string]string{"none": "", "another processor's": arm, "its own": "local:vztmpl/" + name + ` 120MB\n` + arm} {
		said, ran, err := proxmoxHost(t, have, "true", "")
		if err != nil {
			t.Fatalf("with %s: %v\n%s", what, err, said)
		}
		if !strings.Contains(ran, "pct create 105 local:vztmpl/"+name+" ") {
			t.Errorf("with %s it made the container from another template:\n%s", what, ran)
		}
		if got, want := strings.Contains(ran, "pveam download local "+name+"\n"), what != "its own"; got != want {
			t.Errorf("with %s, downloaded: %v, want %v\n%s", what, got, want, ran)
		}
	}
}

// Whatever ends a first install, the operator learns which container is left; an upgrade never offers to delete one.
func TestAFailedProxmoxInstallNamesItsContainer(t *testing.T) {
	const have, left = `local:vztmpl/debian-13-standard_13.6-1_amd64.tar.zst 120MB\n`, "pct destroy 105"
	for _, c := range []struct {
		what, guest, says string
		args              []string
		names, clears     bool
	}{
		{"no address", `case $* in *"hostname -I"*) exit 1 ;; esac`, "no IPv4 address", nil, true, false},
		{"a failed install", `case $* in *update.sh*) exit 1 ;; esac`, "", nil, true, true},
		{"Ctrl-C", `case $* in *update.sh*) kill -INT $PPID; kill -INT $$ ;; esac`, "", nil, true, true},
		{"a failed upgrade", `case $* in *update.sh*) exit 1 ;; esac`, "", []string{"105"}, false, true},
		{"no Guildhall to upgrade", `case $* in "test -x"*) exit 1 ;; esac`, "has no Guildhall to upgrade", []string{"105"}, false, false},
	} {
		said, ran, err := proxmoxHost(t, have, c.guest, "", c.args...)
		if err == nil || !strings.Contains(said, c.says) || strings.Contains(said, left) != c.names {
			t.Errorf("%s: %v\n%s", c.what, err, said)
		}
		if strings.Contains(ran, "rm -rf -- /root/.guildhall-stage.abcdefgh\n") != c.clears {
			t.Errorf("%s: what was staged:\n%s", c.what, ran)
		}
		if strings.Contains(ran, "pct destroy") || len(c.args) > 0 && strings.Contains(ran, "pct create") {
			t.Errorf("%s: it touched a container it should not:\n%s", c.what, ran)
		}
	}
	if said, ran, err := proxmoxHost(t, have, "true", strings.Repeat("0", 64)); err == nil || strings.Contains(ran, "pct") {
		t.Errorf("a wrong checksum: %v\n%s\n%s", err, said, ran)
	}
}
