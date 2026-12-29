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

func releaseFiles(tag string) []string {
	return []string{"compose.yaml", "env.example", "guildhall-" + strings.TrimPrefix(tag, "v") + ".tgz", "guildhall_linux_amd64.tar.gz", "guildhall_linux_arm64.tar.gz", "proxmox.sh", "starter.tar.gz"}
}

func TestReleaseOriginInstructions(t *testing.T) {
	for _, name := range []string{"linux", "docker", "kubernetes", "proxmox"} {
		if !strings.Contains(read(t, "docs/install-"+name+".md"), "../SECURITY.md#check-what-you-downloaded") {
			t.Errorf("no verification for %s", name)
		}
	}
	if !strings.Contains(read(t, "SECURITY.md"), "scripts/verify-release.sh") {
		t.Fatal("verification procedure missing")
	}
	d := t.TempDir()
	bin := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		dir := d
		if name == "gh" {
			dir = bin
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// The verifier must bind each subject to this repository, workflow, ref and revision.
	write("gh", `#!/bin/bash
set -eu
test "$1 $2" = "attestation verify"
test "${*:4}" = "--repo Bochlab/guildhall --cert-identity https://github.com/Bochlab/guildhall/.github/workflows/release.yml@refs/tags/v1.2.3 --source-ref refs/tags/v1.2.3 --source-digest $COMMIT"
echo "$3" >>"$CALLS"
`)
	const payload = "sample"
	files := releaseFiles("v1.2.3")
	var sums string
	for _, f := range files {
		write(f, payload)
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(payload)), f)
	}
	write("checksums.txt", sums)
	digest := "sha256:" + strings.Repeat("b", 64)
	rev := strings.Repeat("a", 40)
	runCheck := func(tag string, ok bool) {
		t.Helper()
		cmd := exec.Command("scripts/verify-release.sh", d, tag, rev, digest)
		cmd.Env = append(os.Environ(), "CALLS="+filepath.Join(bin, "calls"), "PATH="+bin+":"+os.Getenv("PATH"), "COMMIT="+rev)
		if out, err := cmd.CombinedOutput(); (err == nil) != ok {
			t.Fatalf("%s: %v %s", tag, err, out)
		}
	}
	runCheck("v1.2.3", true)
	calls := strings.Fields(read(t, filepath.Join(bin, "calls")))
	if len(calls) != len(files)+2 || calls[len(calls)-1] != "oci://ghcr.io/bochlab/guildhall@"+digest {
		t.Fatalf("subjects %v", calls)
	}
	runCheck("v1.2.4", false)
	write(files[0], "damaged")
	runCheck("v1.2.3", false)
	write(files[0], payload)
	if err := os.Remove(filepath.Join(d, files[1])); err != nil {
		t.Fatal(err)
	}
	runCheck("v1.2.3", false)
}

func TestRecordedBuildInputs(t *testing.T) {
	out, err := exec.Command("scripts/build-inputs.sh").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != read(t, "deploy/build-inputs.txt") {
		t.Fatal("inputs changed: review scripts/build-inputs.sh output against deploy/build-inputs.txt")
	}
}
