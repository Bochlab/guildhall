package deploy_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	wizardCT      = "deploy/proxmox/ct/guildhall.sh"
	wizardInstall = "deploy/proxmox/install/guildhall-install.sh"
)

// function is one function of a script of the wizard.
func function(t *testing.T, script, name string) string {
	t.Helper()
	f := regexp.MustCompile(`(?ms)^function ` + name + `\(\) \{.*?^\}`).FindString(read(t, script))
	if f == "" {
		t.Fatalf("%s has no %s", script, name)
	}
	return f
}

// Both scripts run on their own, so each holds the function. It must be the same one.
func TestTheWizardDownloadsOneWay(t *testing.T) {
	if function(t, wizardCT, "fetch_guildhall") != function(t, wizardInstall, "fetch_guildhall") {
		t.Errorf("fetch_guildhall in %s and %s differ", wizardCT, wizardInstall)
	}
}

// A download that is not what the release's checksum list names changes nothing, and before the first full release the
// wizard takes the newest prerelease.
func TestTheWizardTakesOnlyWhatTheReleaseNames(t *testing.T) {
	for _, c := range []struct {
		what, latest, asked, pinned, sum, says string
		works                                  bool
	}{
		{"the latest release", "https://github.com/Bochlab/guildhall/releases/tag/v1.2.3", "", "", "", "Downloaded Guildhall v1.2.3", true},
		{"only a prerelease", "https://github.com/Bochlab/guildhall/releases", "", "", "", "Downloaded Guildhall v1.3.0-rc.1", true},
		{"the one the update found", "", "v1.4.0", "v1.1.0", "", "Downloaded Guildhall v1.4.0", true},
		{"the one the install names", "", "", "v1.1.0", "", "Downloaded Guildhall v1.1.0", true},
		{"a damaged download", "https://github.com/Bochlab/guildhall/releases/tag/v1.2.3", "", "", strings.Repeat("0", 64), "Nothing was changed", false},
		{"a list without the archive", "https://github.com/Bochlab/guildhall/releases/tag/v1.2.3", "", "", "-", "Nothing was changed", false},
	} {
		dir := t.TempDir()
		opt, unpack := filepath.Join(dir, "opt"), filepath.Join(dir, "guildhall-v1.2.3-linux-amd64")
		if err := os.MkdirAll(filepath.Join(opt, "guildhall"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(opt, "guildhall", "old"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		os.Mkdir(unpack, 0o755)
		if err := os.WriteFile(filepath.Join(unpack, "install.sh"), []byte("new"), 0o755); err != nil {
			t.Fatal(err)
		}
		archive := filepath.Join(dir, "archive")
		if out, err := exec.Command("tar", "-czf", archive, "-C", dir, filepath.Base(unpack)).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		b, _ := os.ReadFile(archive)
		line := fmt.Sprintf("%x  guildhall_linux_amd64.tar.gz\n", sha256.Sum256(b))
		switch c.sum {
		case "":
		case "-":
			line = strings.Replace(line, "amd64", "arm64", 1)
		default:
			line = c.sum + "  guildhall_linux_amd64.tar.gz\n"
		}
		if err := os.WriteFile(filepath.Join(dir, "sums"), []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
		script := strings.ReplaceAll(function(t, wizardCT, "fetch_guildhall"), "/opt/guildhall", opt+"/guildhall") + `
arch_resolve() { echo amd64; }
msg_info() { echo "$1"; }; msg_ok() { echo "$1"; }; msg_error() { echo "$1"; }
curl() {
  local out='' url=${!#}
  [[ "$*" == *'--proto =https'* ]] || return 1
  while (( $# )); do [[ $1 != -o ]] || out=$2; shift; done
  case $url in
  https://github.com/Bochlab/guildhall/releases/latest) printf %s "$LATEST" ;;
  https://api.github.com/repos/Bochlab/guildhall/releases?per_page=1) printf '[\n  {\n    "tag_name": "v1.3.0-rc.1",\n    "name": "v1.3.0-rc.1"\n' ;;
  https://github.com/Bochlab/guildhall/releases/download/v*/checksums.txt) cp sums "$out" ;;
  https://github.com/Bochlab/guildhall/releases/download/v*/guildhall_linux_amd64.tar.gz) cp archive "$out" ;;
  *) return 22 ;;
  esac
}
set -eEuo pipefail
fetch_guildhall`
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "LATEST="+c.latest, "CHECK_UPDATE_RELEASE="+c.asked, "APPLICATION_VERSION="+c.pinned)
		out, err := cmd.CombinedOutput()
		if (err == nil) != c.works || !strings.Contains(string(out), c.says) {
			t.Errorf("%s: %v\n%s", c.what, err, out)
		}
		_, old := os.Stat(filepath.Join(opt, "guildhall", "old"))
		_, now := os.Stat(filepath.Join(opt, "guildhall", "install.sh"))
		if (old == nil) == c.works || (now == nil) != c.works {
			t.Errorf("%s: what is unpacked is wrong: old %v, new %v", c.what, old, now)
		}
	}
}

// The wizard's code runs as root on the host, so it is always the one that was tried.
func TestTheWizardIsAFixedRevision(t *testing.T) {
	pin := regexp.MustCompile(`(?m)^export COMMUNITY_SCRIPTS_CORE_URL="https://raw\.githubusercontent\.com/community-scripts/core/[0-9a-f]{40}"$`)
	if !pin.MatchString(read(t, "deploy/proxmox/launch.sh")) {
		t.Error("launch.sh does not name one revision of the wizard")
	}
}

// An update saves the data first. When a step fails, the program before it stays, the wizard still offers the release, and
// no part of a backup is left that looks like a whole one.
func TestTheWizardsUpdateBacksUpFirst(t *testing.T) {
	for _, c := range []struct {
		what, backup, install, free, steps, stamp string
		works                                     bool
		backups                                   int
	}{
		{"an update", "tar -cz -C /etc hostname", "true", "1000", "fetch backup install ", "2.0.0", true, 1},
		{"a backup that fails", "echo part; false", "true", "1000", "fetch backup ", "1.0.0", false, 0},
		{"a backup that cannot be read", "echo part", "true", "1000", "fetch backup ", "1.0.0", false, 0},
		{"a full disk", "tar -cz -C /etc hostname", "true", "1", "fetch backup ", "1.0.0", false, 1},
		{"an installer that fails", "tar -cz -C /etc hostname", "false", "1000", "fetch backup install ", "1.0.0", false, 1},
	} {
		dir := t.TempDir()
		for _, d := range []string{"root", "run", "etc/guildhall", "opt/guildhall", "usr/local/bin", "usr/local/libexec"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for file, text := range map[string]string{
			"root/.guildhall":             "1.0.0\n",
			"etc/guildhall/guildhall.env": "KEY=x",
			"usr/local/libexec/guildhall": "old",
			"usr/local/bin/guildhall":     "#!/bin/bash\nprintf 'backup ' >>" + dir + "/steps\n" + c.backup,
			"opt/guildhall/install.sh":    "printf 'install ' >>" + dir + "/steps\n" + c.install,
			"opt/guildhall/guildhall":     "the new program",
			"root/.guildhall.abcdefgh":    "of a killed run",
		} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		script := regexp.MustCompile(`/(root|run|etc|opt|usr)\b`).ReplaceAllString(function(t, wizardCT, "update_script"), dir+"/$1") + `
header_info() { :; }; check_container_storage() { :; }; check_container_resources() { :; }
check_for_gh_release() { :; }
msg_info() { :; }; msg_ok() { :; }; msg_error() { echo "$1"; }
fetch_guildhall() { printf 'fetch ' >>steps; GUILDHALL_TAG=v2.0.0; }
df() { printf 'Avail\n%s\n' "$FREE"; }
STD=
set -eEuo pipefail
update_script`
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "HOME="+filepath.Join(dir, "root"), "FREE="+c.free)
		out, err := cmd.CombinedOutput()
		if (err == nil) != c.works {
			t.Errorf("%s: %v\n%s", c.what, err, out)
		}
		steps, _ := os.ReadFile(filepath.Join(dir, "steps"))
		stamp, _ := os.ReadFile(filepath.Join(dir, "root/.guildhall"))
		if string(steps) != c.steps || strings.TrimSpace(string(stamp)) != c.stamp {
			t.Errorf("%s: steps %q, version %q\n%s", c.what, steps, stamp, out)
		}
		saved, _ := filepath.Glob(filepath.Join(dir, "root/guildhall-backup.*"))
		left, _ := filepath.Glob(filepath.Join(dir, "root/.guildhall.*"))
		if len(saved) != c.backups || len(left) != 0 {
			t.Errorf("%s: backups %v, left over %v", c.what, saved, left)
		}
		for _, d := range saved {
			for _, f := range []string{"data.tar.gz", "settings.tar.gz"} {
				if i, err := os.Stat(filepath.Join(d, f)); err != nil || i.Mode().Perm() != 0o600 {
					t.Errorf("%s: %s: %v %v", c.what, f, i, err)
				}
			}
		}
	}
}
