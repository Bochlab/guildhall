package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain is guildhall itself when a test starts this binary again as the program.
func TestMain(m *testing.M) {
	if os.Getenv("GUILDHALL_AS_PROGRAM") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// program runs guildhall with args and an environment of its own, and settings as the wrapper of the Linux install hands
// them down.
func program(t *testing.T, settings string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "guildhall.env")
	if err := os.WriteFile(file, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out, errs bytes.Buffer
	cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
	cmd.Env = []string{"GUILDHALL_AS_PROGRAM=1", "GUILDHALL_SETTINGS_FD=3", "GUILDHALL_DATA_DIR=/nonexistent"}
	cmd.ExtraFiles, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = []*os.File{f}, &out, &errs, time.Second
	if err := cmd.Run(); err != nil && !errors.As(err, new(*exec.ExitError)) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errs.String()
}

// A word that is no command never starts a server, which would make a database of its own where it was typed.
func TestAnUnknownCommandIsRefused(t *testing.T) {
	for _, word := range []string{"backpu", "--foo", ""} {
		if code, out, errs := program(t, "", word); code != 2 || out != "" || !strings.Contains(errs, "usage:") {
			t.Errorf("%q: %d %q %q", word, code, out, errs)
		}
	}
	if code, out, _ := program(t, "", "--help"); code != 0 || !strings.Contains(out, "guildhall backup") {
		t.Errorf("--help: %d %q", code, out)
	}
}

// On Linux the wrapper hands a command the service's settings as file 3, here without a newline at their end.
func TestACommandHasTheServicesSettings(t *testing.T) {
	dir := t.TempDir()
	code, _, errs := program(t, "  GUILDHALL_DATA_DIR='"+dir+"'", "backup")
	if _, err := os.Stat(filepath.Join(dir, "guildhall.db")); err != nil || code != 1 || !strings.Contains(errs, "never run on this database") {
		t.Errorf("a backup of nothing: %d %s %v", code, errs, err)
	}
}

// Each value here is what systemd 257 made of the line (EnvironmentFile= of a unit, asked in a Debian 13 container).
func TestTheSettingsAreReadAsSystemdDoes(t *testing.T) {
	const file = `
# A=comment
; B=comment
C=plain
  D=blanks before
E = blanks around   ` + `
F="double"
G='single \n \" $x'
H="say \"hi\" \\ \$x \n"
I=mid"dle"
J="one" 'two' three  ` + `
K=a\ b\
c
L="two
lines"
M=
N="kept "  ` + `
export O=no
no assignment
P=postgres://u:p%20w@db:5432/g?sslmode=verify-full&x=#1
Q=last`
	want := map[string]string{
		"C": "plain", "D": "blanks before", "E": "blanks around", "F": "double", "G": `single \n \" $x`, "H": `say "hi" \ $x \n`,
		"I": `mid"dle"`, "J": "onetwothree", "K": "a bc", "L": "two\nlines", "M": "", "N": "kept ", "export O": "no",
		"P": "postgres://u:p%20w@db:5432/g?sslmode=verify-full&x=#1", "Q": "last",
	}
	if got := environment(file); !maps.Equal(got, want) {
		t.Errorf("read %q,\nwant %q", got, want)
	}
}
