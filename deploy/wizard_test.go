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

// fetches is the function with which the wizard's scripts download a release.
func fetches(t *testing.T, script string) string {
	t.Helper()
	f := regexp.MustCompile(`(?ms)^function fetch_guildhall\(\) \{.*?^\}`).FindString(read(t, script))
	if f == "" {
		t.Fatalf("%s has no fetch_guildhall", script)
	}
	return f
}

// Both scripts run on their own, so each holds the function. It must be the same one.
func TestTheWizardDownloadsOneWay(t *testing.T) {
	if fetches(t, wizardCT) != fetches(t, wizardInstall) {
		t.Errorf("fetch_guildhall in %s and %s differ", wizardCT, wizardInstall)
	}
}

// A download that is not what the release's checksum list names changes nothing, and before the first full release the
// wizard takes the newest prerelease.
func TestTheWizardTakesOnlyWhatTheReleaseNames(t *testing.T) {
	for _, c := range []struct {
		what, latest, asked, sum, says string
		works                          bool
	}{
		{"the latest release", "https://github.com/Bochlab/guildhall/releases/tag/v1.2.3", "", "", "Downloaded Guildhall v1.2.3", true},
		{"only a prerelease", "https://github.com/Bochlab/guildhall/releases", "", "", "Downloaded Guildhall v1.3.0-rc.1", true},
		{"the one the update found", "", "v1.4.0", "", "Downloaded Guildhall v1.4.0", true},
		{"a damaged download", "https://github.com/Bochlab/guildhall/releases/tag/v1.2.3", "", strings.Repeat("0", 64), "Nothing was changed", false},
		{"a list without the archive", "https://github.com/Bochlab/guildhall/releases/tag/v1.2.3", "", "-", "Nothing was changed", false},
	} {
		dir := t.TempDir()
		opt, unpack := filepath.Join(dir, "opt"), filepath.Join(dir, "guildhall-v1.2.3-linux-amd64")
		os.MkdirAll(filepath.Join(opt, "guildhall"), 0o755)
		os.WriteFile(filepath.Join(opt, "guildhall", "old"), nil, 0o644)
		os.Mkdir(unpack, 0o755)
		os.WriteFile(filepath.Join(unpack, "install.sh"), []byte("new"), 0o755)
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
		os.WriteFile(filepath.Join(dir, "sums"), []byte(line), 0o644)
		script := strings.ReplaceAll(fetches(t, wizardCT), "/opt/guildhall", opt+"/guildhall") + `
arch_resolve() { echo amd64; }
msg_info() { echo "$1"; }; msg_ok() { echo "$1"; }; msg_error() { echo "$1"; }
curl() {
  local out='' url=${!#}
  while (( $# )); do [[ $1 != -o ]] || out=$2; shift; done
  case $url in
  */latest) printf %s "$LATEST" ;;
  *per_page=1) printf '[\n  {\n    "tag_name": "v1.3.0-rc.1",\n    "name": "v1.3.0-rc.1"\n' ;;
  */checksums.txt) cp sums "$out" ;;
  */guildhall_linux_amd64.tar.gz) cp archive "$out" ;;
  *) return 22 ;;
  esac
}
set -eEuo pipefail
fetch_guildhall`
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "LATEST="+c.latest, "CHECK_UPDATE_RELEASE="+c.asked)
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
