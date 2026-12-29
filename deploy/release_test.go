package deploy_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The release these tests make, and the next one. No tag has their names.
const (
	madeRelease = "v0.0.1-rehearsal.1"
	nextRelease = "v0.0.1-rehearsal.2"
)

// needsRelease skips what builds the whole release, unless scripts/test.sh package asked for it.
func needsRelease(t *testing.T) {
	t.Helper()
	if os.Getenv("GUILDHALL_RELEASE") != "1" {
		t.Skip("scripts/test.sh package runs this")
	}
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// packed is the folder of the release files, made once by scripts/package.sh as the release workflow does.
func packed(t *testing.T) string {
	t.Helper()
	dir, err := makeRelease()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

var makeRelease = sync.OnceValues(func() (string, error) {
	tmp, err := os.MkdirTemp("", "release-") // in the folder scripts/test.sh deletes
	if err != nil {
		return "", err
	}
	dir := filepath.Join(tmp, "files")
	if out, err := exec.Command("scripts/package.sh", madeRelease, dir).CombinedOutput(); err != nil {
		return "", fmt.Errorf("scripts/package.sh: %w\n%s", err, out)
	}
	return dir, nil
})

// unpack reads an archive into memory, by the names below its one folder.
func unpack(t *testing.T, path string) map[string]*tarFile {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*tarFile{}
	for r := tar.NewReader(z); ; {
		h, err := r.Next()
		if err == io.EOF {
			return out
		} else if err != nil {
			t.Fatal(err)
		}
		if h.Uid != 0 || h.Gid != 0 {
			t.Errorf("%s: %s belongs to %d:%d", path, h.Name, h.Uid, h.Gid)
		}
		if h.Typeflag == tar.TypeReg {
			b, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			_, name, _ := strings.Cut(h.Name, "/")
			out[name] = &tarFile{b, h.FileInfo().Mode().Perm()}
		}
	}
}

type tarFile struct {
	data []byte
	mode os.FileMode
}

var machines = map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}

// program checks one build: for its processor, static, and of the version made.
func program(t *testing.T, arch string, b []byte) {
	t.Helper()
	f, err := elf.NewFile(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("%s: %v", arch, err)
	}
	if f.Machine != machines[arch] {
		t.Errorf("the %s program is for %s", arch, f.Machine)
	}
	if libs, _ := f.ImportedLibraries(); len(libs) > 0 {
		t.Errorf("the %s program needs %v", arch, libs)
	}
	if !bytes.Contains(b, []byte(madeRelease)) {
		t.Errorf("the %s program does not name %s", arch, madeRelease)
	}
}

// notices checks that a file of notices covers the program and the web app, and says where the source of each part under
// the Mozilla Public License is. The web app's build checks its own list against what is in it.
func notices(t *testing.T, where, text string) {
	t.Helper()
	want := []string{"Go, its runtime and standard library (go", read(t, "web/public/licenses.txt")}
	list := "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}"
	cmd := exec.Command("go", "list", "-deps", "-f", list, "./cmd/guildhall")
	cmd.Stderr = os.Stderr // what it downloads first is not part of the list
	mods, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, m := range strings.Split(strings.TrimSpace(string(mods)), "\n") {
		if m != "" {
			want = append(want, "\n"+m+" (")
		}
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %.80q", where, w)
		}
	}
	parts := 0
	heads := regexp.MustCompile(`(?m)^(\S+ v\S+) \([^)\n]+\)$`).FindAllStringSubmatchIndex(text, -1)
	for i, h := range heads {
		end := len(text)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		// The license's own name is in its first lines; a file on others' parts names it further down.
		top := strings.Join(strings.SplitN(text[h[1]:end], "\n", 12)[:min(11, strings.Count(text[h[1]:end], "\n"))], "\n")
		if strings.Contains(top, "Mozilla Public License") {
			parts++
			if !strings.Contains(top, "Its source is at https://github.com/") {
				t.Errorf("%s does not say where the source of %s is", where, text[h[2]:h[3]])
			}
		}
	}
	if parts == 0 {
		t.Errorf("%s has no Go part under the Mozilla Public License, which the program has", where)
	}
}

// Every file of a release is there, whole and of its version, for both processors, and carries its licenses.
func TestTheReleaseFilesAreWhole(t *testing.T) {
	needsRelease(t)
	dir := packed(t)
	chart := "guildhall-" + strings.TrimPrefix(madeRelease, "v") + ".tgz"
	want := append(releaseFiles(madeRelease), "checksums.txt")
	var got []string
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		got = append(got, f.Name())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("the files: %v, want %v", got, want)
	}
	sums := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(read(t, filepath.Join(dir, "checksums.txt"))), "\n") {
		sum, name, _ := strings.Cut(l, "  ")
		sums[name] = sum
	}
	for _, name := range want {
		if name == "checksums.txt" {
			continue
		}
		if sum := sha256.Sum256([]byte(read(t, filepath.Join(dir, name)))); sums[name] != hex.EncodeToString(sum[:]) {
			t.Errorf("the checksum of %s: %q", name, sums[name])
		}
	}
	for arch := range machines {
		a := unpack(t, filepath.Join(dir, "guildhall_linux_"+arch+".tar.gz"))
		modes := map[string]os.FileMode{"guildhall": 0o755, "install.sh": 0o755, "update.sh": 0o755, "guildhall.service": 0o644, "LICENSE": 0o644, "NOTICE": 0o644, "THIRD_PARTY_NOTICES.txt": 0o644}
		if got, want := slices.Sorted(maps.Keys(a)), slices.Sorted(maps.Keys(modes)); !slices.Equal(got, want) {
			t.Fatalf("the %s archive: %v, want %v", arch, got, want)
		}
		for name, mode := range modes {
			if a[name].mode != mode {
				t.Errorf("%s in the %s archive: %v, want %v", name, arch, a[name].mode, mode)
			}
			if own := map[string]string{"install.sh": "deploy/install.sh", "update.sh": "deploy/update.sh", "guildhall.service": "deploy/guildhall.service", "LICENSE": "LICENSE", "NOTICE": "NOTICE"}[name]; own != "" && string(a[name].data) != read(t, own) {
				t.Errorf("%s in the %s archive is not the one here", name, arch)
			}
		}
		program(t, arch, a["guildhall"].data)
		notices(t, "the "+arch+" archive", string(a["THIRD_PARTY_NOTICES.txt"].data))
	}
	meta := run(t, "helm", "show", "chart", filepath.Join(dir, chart))
	for _, line := range []string{"version: " + strings.TrimPrefix(madeRelease, "v"), "appVersion: " + madeRelease} {
		if !strings.Contains(meta, line+"\n") {
			t.Errorf("the chart lacks %q:\n%s", line, meta)
		}
	}
}

// The image holds, for both processors, the very program of the archives, and its licenses.
func TestTheImageHoldsTheProgramOfTheArchives(t *testing.T) {
	needsRelease(t)
	dir, image := packed(t), t.TempDir()
	run(t, "docker", "buildx", "build", "--platform", "linux/amd64,linux/arm64", "--build-arg", "VERSION="+madeRelease, "-o", "type=local,dest="+image, ".")
	for arch := range machines {
		root := filepath.Join(image, "linux_"+arch)
		if a := unpack(t, filepath.Join(dir, "guildhall_linux_"+arch+".tar.gz")); read(t, filepath.Join(root, "guildhall")) != string(a["guildhall"].data) {
			t.Errorf("the %s image holds another program than the archive", arch)
		}
		doc := filepath.Join(root, "usr/share/doc/guildhall")
		for _, name := range []string{"LICENSE", "NOTICE"} {
			if read(t, filepath.Join(doc, name)) != read(t, name) {
				t.Errorf("the %s image lacks %s", arch, name)
			}
		}
		z, err := gzip.NewReader(strings.NewReader(read(t, filepath.Join(doc, "THIRD_PARTY_NOTICES.txt.gz"))))
		if err != nil {
			t.Fatalf("the notices in the %s image: %v", arch, err)
		}
		text, _ := io.ReadAll(z)
		notices(t, "the "+arch+" image", string(text))
	}
}

// guest is a machine with systemd to install on: a container of Podman without root, so nothing in it reaches this one.
// It ends by itself, also when the test is killed.
type guest struct {
	t    *testing.T
	name string
}

func newGuest(t *testing.T) guest {
	t.Helper()
	if _, err := exec.LookPath("podman"); err != nil {
		t.Fatal("this needs podman: ", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Containerfile"), []byte(`FROM docker.io/library/debian:13@sha256:44d3090379a2b9c3035efbb6c4176fcd8f10c4ee8cb929b545126f6dc320b02f
RUN apt-get -o Acquire::Retries=3 update && apt-get -o Acquire::Retries=3 install -y --no-install-recommends systemd systemd-sysv openssl curl ca-certificates
CMD ["/sbin/init"]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, "podman", "build", "-q", "-t", "localhost/guildhall-test-guest", dir)
	g := guest{t, "guildhall-guest-" + strings.ToLower(rand.Text())}
	// The service gets a view of its own of the file system, for which systemd mounts, as in a container of Proxmox VE.
	run(t, "podman", "run", "-d", "--rm", "--name", g.name, "--timeout", "900", "--systemd=always", "--cap-add", "SYS_ADMIN", "localhost/guildhall-test-guest")
	t.Cleanup(func() { exec.Command("podman", "rm", "-f", "-t", "0", g.name).Run() })
	var state string
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		state, _ = g.try("systemctl is-system-running || true")
		if state == "running" || state == "degraded" { // a unit of Debian's own that fails here is not ours
			return g
		}
	}
	logs, _ := exec.Command("podman", "logs", g.name).CombinedOutput()
	info, _ := exec.Command("podman", "info", "--format", "cgroups {{.Host.CgroupsVersion}} by {{.Host.CgroupManager}}, controllers {{.Host.CgroupControllers}}").CombinedOutput()
	t.Fatalf("systemd did not start in the guest: %s\n%s\n%s", state, logs, info)
	return g
}

func (g guest) try(script string) (string, error) {
	out, err := exec.Command("podman", "exec", g.name, "bash", "-euo", "pipefail", "-c", script).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (g guest) do(script string) string {
	g.t.Helper()
	out, err := g.try(script)
	if err != nil {
		g.t.Fatalf("%s: %v\n%s", script, err, out)
	}
	return out
}

// refused runs what must fail with this said.
func (g guest) refused(script, why string) {
	g.t.Helper()
	if out, err := g.try(script); err == nil || !strings.Contains(out, why) {
		g.t.Errorf("%s: %v, want it refused with %q\n%s", script, err, why, out)
	}
}

const staged = "/root/guildhall-update"

// stage puts an archive and its checksum where the updater looks, as proxmox.sh or an operator does.
func (g guest) stage(archive string) {
	g.t.Helper()
	g.do("rm -rf " + staged + " && install -d -m 0700 " + staged)
	run(g.t, "podman", "cp", archive, g.name+":"+staged+"/guildhall_linux_amd64.tar.gz")
	g.do("cd " + staged + " && sha256sum guildhall_linux_amd64.tar.gz >checksums.txt")
}

// install is a first install, by the updater of the archive itself. Without a URL it takes the guest's address.
func (g guest) install(archive, url string) {
	g.t.Helper()
	g.stage(archive)
	g.do("cd " + staged + " && tar -xOzf guildhall_linux_amd64.tar.gz --wildcards '*/update.sh' >update.sh && URL='" + url + "' bash ./update.sh " + staged)
}

const call = `curl -fsSk --resolve guildhall.example.com:8080:127.0.0.1 -H 'Content-Type: application/json' https://guildhall.example.com:8080`

const (
	firstAdmin = "admin@example.com"
	password   = "correct horse battery"
)

// logsIn reports whether the first Admin's account is there and works.
func (g guest) logsIn() bool {
	_, err := g.try(call + `/api/login -d '{"email":"` + firstAdmin + `","password":"` + password + `"}'`)
	return err == nil
}

func (g guest) version() string { g.t.Helper(); return g.do("guildhall version") }

// state is what a refused or unneeded update leaves as it was: the process, the program, the settings, the backups, and no
// leftovers.
func (g guest) state() string {
	g.t.Helper()
	return g.do("systemctl show -p MainPID -p ActiveState guildhall; guildhall version; sha256sum /etc/guildhall/* /usr/local/libexec/guildhall; ls -dA /root/.guildhall* /root/guildhall-backup.* 2>/dev/null || true")
}

// repack makes an archive with something changed in its folder by script.
func repack(t *testing.T, archive, script string) string {
	t.Helper()
	dir := t.TempDir()
	run(t, "tar", "-xzf", archive, "-C", dir)
	folders, _ := filepath.Glob(filepath.Join(dir, "guildhall-*"))
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", script)
	cmd.Dir = folders[0]
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", script, err, out)
	}
	out := filepath.Join(dir, "changed.tar.gz")
	run(t, "tar", "-czf", out, "-C", dir, "--owner=0", "--group=0", filepath.Base(folders[0]))
	return out
}

// An operator installs Guildhall in a guest of its own, updates it, and moves it to another from the backup. Whatever goes
// wrong on the way leaves the records, the settings and a running Guildhall, and the same command again finishes the work.
func TestAnUpdateKeepsWhatIsThere(t *testing.T) {
	needsRelease(t)
	first := filepath.Join(packed(t), "guildhall_linux_amd64.tar.gz")
	// The next version is the same program under another name of the same length: a build of its own would compile everything again.
	b := unpack(t, first)["guildhall"].data
	if len(madeRelease) != len(nextRelease) || !bytes.Contains(b, []byte(madeRelease)) {
		t.Fatalf("the program of %s cannot be renamed to %s", madeRelease, nextRelease)
	}
	program := filepath.Join(t.TempDir(), "guildhall")
	if err := os.WriteFile(program, bytes.ReplaceAll(b, []byte(madeRelease), []byte(nextRelease)), 0o755); err != nil {
		t.Fatal(err)
	}
	next := repack(t, first, "cp "+program+" guildhall")

	g := newGuest(t)
	// Without an address to give people, nothing is set up that a second try would stumble over.
	g.stage(first)
	g.do("printf '#!/bin/sh\\necho fd00::1\\n' >/usr/local/sbin/hostname && chmod 0755 /usr/local/sbin/hostname")
	g.refused("cd "+staged+" && tar -xOzf guildhall_linux_amd64.tar.gz --wildcards '*/update.sh' >update.sh && bash ./update.sh "+staged, "this machine has no IPv4 address")
	g.do("rm /usr/local/sbin/hostname")
	g.install(first, "https://guildhall.example.com:8080")
	if v := g.version(); v != madeRelease {
		t.Fatalf("installed %s", v)
	}
	g.do(`token=$(guildhall setup-token | grep -oE '[A-Za-z0-9_-]{20,}' | tail -1); ` + call + `/api/setup -d "{\"token\":\"$token\",\"email\":\"` + firstAdmin + `\",\"password\":\"` + password + `\"}"`)
	g.do("echo '# a line of the operator' >>/etc/guildhall/guildhall.env")
	if !g.logsIn() {
		t.Fatal("the first Admin cannot log in")
	}

	before := g.state()
	same := func(what string) {
		t.Helper()
		if after := g.state(); after != before {
			t.Fatalf("%s changed something:\n%s\n\nwas\n%s", what, after, before)
		}
	}
	if out := g.do("update"); !strings.Contains(out, "is already running") {
		t.Errorf("the same build again: %s", out)
	}
	same("the same build again")

	g.stage(next)
	g.refused("EXPECTED_VERSION="+madeRelease+" update", "unexpected release version")
	same("a mismatched release")
	g.do("cd " + staged + " && printf x >>guildhall_linux_amd64.tar.gz")
	g.refused("update", "FAILED")
	same("a package that is not the one of its checksum")
	g.do("cd " + staged + " && sha256sum guildhall_linux_amd64.tar.gz | sed s/amd64/arm64/ >checksums.txt")
	g.refused("update", "need exactly one checksum")
	same("a package without a checksum")
	g.stage(repack(t, next, "rm install.sh"))
	g.refused("update", "incomplete package")
	same("a package that lacks a file")
	g.stage(next)
	g.refused("exec 8>/run/guildhall-update.lock; flock -n 8; update", "another install or update is running")
	same("a second update beside the first")

	// The backup fails: nothing is installed. The guest's own command stands in for the program that could not write one.
	g.do("cp -p /usr/local/bin/guildhall /root/command && sed -i '2i [ \"${1:-}\" != backup ] || { echo part of a backup; exit 1; }' /usr/local/bin/guildhall")
	g.refused("update", "Backing up Guildhall before installing "+nextRelease)
	g.do("mv /root/command /usr/local/bin/guildhall")
	same("an update whose backup failed")

	// It is killed once the new program is in place and before the restart. systemctl is the installer's next step.
	g.do(`printf '#!/bin/sh\nkill -9 $(cat /run/update.pid) $PPID\n' >/usr/local/sbin/systemctl && chmod 0755 /usr/local/sbin/systemctl`)
	if out, err := g.try("setsid -w bash -c 'echo $$ >/run/update.pid; exec update'"); err == nil || !strings.Contains(out, "did not exit normally") {
		t.Fatalf("the update was not killed: %v\n%s", err, out)
	}
	g.do("rm /usr/local/sbin/systemctl")
	if n := g.do("cmp -s /usr/local/libexec/guildhall /proc/$(systemctl show -P MainPID guildhall)/exe && echo same || echo other"); n != "other" {
		t.Fatal("the kill came too early to say anything")
	}
	if !g.logsIn() {
		t.Error("Guildhall stopped with the update")
	}
	backups := g.do("ls -d /root/guildhall-backup.*")
	rollback := filepath.Join(t.TempDir(), "backup")
	run(t, "podman", "cp", g.name+":"+backups, rollback)
	if g.do("ls -A /root | grep -c '^.guildhall'") != "1" {
		t.Error("the killed update left nothing for the next one to delete")
	}
	if out := g.do("update"); strings.Contains(out, "already running") || !strings.Contains(out, "Guildhall "+nextRelease+" runs at https://guildhall.example.com:8080") {
		t.Errorf("the retry: %s", out)
	}
	if v := g.version(); v != nextRelease || !g.logsIn() {
		t.Fatalf("after the retry: %s, or the records are gone", v)
	}
	if out := g.do("tail -1 /etc/guildhall/guildhall.env; ls -A /root | grep '^.guildhall' || true"); out != "# a line of the operator" {
		t.Errorf("the settings, and what is left: %s", out)
	}
	if now := g.do("ls -d /root/guildhall-backup.*"); !strings.Contains(now, backups) || now == backups {
		t.Errorf("the backups: %s, were %s", now, backups)
	}
	before = g.state()
	g.do("update")
	same("the next build again")

	// A new guest takes the records and settings from the last backup, by the guides' own steps.
	moved := t.TempDir()
	run(t, "podman", "cp", g.name+":"+g.do("ls -td /root/guildhall-backup.* | head -1"), filepath.Join(moved, "backup"))
	g.do("systemctl stop guildhall")
	h := newGuest(t)
	h.do("printf '#!/bin/sh\\necho fd00::1 192.0.2.5 192.0.2.6\\n' >/usr/local/sbin/hostname && chmod 0755 /usr/local/sbin/hostname")
	h.install(next, "")
	if url := h.do("grep ^GUILDHALL_URL= /etc/guildhall/guildhall.env"); url != "GUILDHALL_URL=https://192.0.2.5:8080" {
		t.Errorf("without a URL it took %s", url)
	}
	run(t, "podman", "cp", filepath.Join(moved, "backup"), h.name+":/root/backup")
	if h.logsIn() {
		t.Fatal("a new install knows the Admin")
	}
	const restoreGuest = "systemctl stop guildhall && rm -r /var/lib/guildhall/* && tar -xzf /root/backup/settings.tar.gz -C /etc && guildhall restore </root/backup/data.tar.gz && systemctl start guildhall && for _ in {1..120}; do ! guildhall healthcheck >/dev/null 2>&1 || exit 0; sleep 0.5; done; journalctl -u guildhall -n 30 --no-pager; exit 1"
	h.do(restoreGuest)
	if !h.logsIn() || h.do("tail -1 /etc/guildhall/guildhall.env") != "# a line of the operator" {
		t.Error("the restore lost the records or the settings")
	}

	// Roll back offline in another isolated guest. Only the first build reads
	// its own pre-upgrade backup, never a database opened by the second build.
	h.do("systemctl stop guildhall")
	old := newGuest(t)
	old.install(first, "https://guildhall.example.com:8080")
	run(t, "podman", "cp", rollback, old.name+":/root/backup")
	old.do(restoreGuest)
	old.do("systemctl restart guildhall && for _ in {1..120}; do guildhall healthcheck >/dev/null 2>&1 && exit 0; sleep 0.5; done; exit 1")
	if old.version() != madeRelease || !old.logsIn() || old.do("tail -1 /etc/guildhall/guildhall.env") != "# a line of the operator" {
		t.Fatal("rollback did not restore the previous installation")
	}
}
