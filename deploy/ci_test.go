package deploy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type workflow struct {
	Jobs map[string]struct {
		If       string
		Uses     string
		Needs    any
		Strategy struct{ Matrix map[string][]any }
		Steps    []struct{ Name, If, Uses, Run string }
	}
}

func readWorkflow(t *testing.T, path string) workflow {
	t.Helper()
	var w workflow
	if err := yaml.Unmarshal([]byte(read(t, path)), &w); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return w
}

// scripts/test.sh ci is how a pull request is green the first time, so it runs what CI runs: each suite that a job calls is on
// its list, and no job checks anything beside a suite.
func TestTheLocalCommandRunsWhatCIRuns(t *testing.T) {
	out, err := exec.Command("scripts/test.sh", "needed").Output()
	if err != nil {
		t.Fatal(err)
	}
	local := strings.Fields(string(out))
	call := regexp.MustCompile(`^scripts/test\.sh (\S+)( --shard=\S+)?$`)
	// Steps that only prepare the runner, or tell the suites which there are.
	setup := regexp.MustCompile(`^(sudo apt-get |docker buildx create |sudo loginctl enable-linger |echo "commits=|suites=\$\(scripts/test\.sh needed |scripts/test\.sh guards )`)
	matrix := regexp.MustCompile(`\$\{\{ matrix\.(\w+) \}\}`)
	var called []string
	ci := readWorkflow(t, ".github/workflows/ci.yml")
	for name, job := range ci.Jobs {
		steps := job.Steps
		if file, ok := strings.CutPrefix(job.Uses, "./"); ok {
			steps = nil
			for _, j := range readWorkflow(t, file).Jobs {
				steps = append(steps, j.Steps...)
			}
		}
		if name == "test" {
			continue // it only reads what became of the others: below
		}
		for _, s := range steps {
			run := strings.TrimSpace(s.Run)
			if run == "" || setup.MatchString(run) {
				continue
			}
			m := call.FindStringSubmatch(matrix.ReplaceAllString(strings.ReplaceAll(run, "${{ matrix.part }}/${{ strategy.job-total }}", "part"), "matrix.$1"))
			if m == nil {
				t.Errorf("the job %s of ci.yml runs something that scripts/test.sh ci does not. Make it a suite: %s", name, run)
				continue
			}
			suites := []string{m[1]}
			if key, ok := strings.CutPrefix(m[1], "matrix."); ok {
				suites = nil
				for _, v := range job.Strategy.Matrix[key] {
					suites = append(suites, v.(string))
				}
			}
			for _, suite := range suites {
				if suite != "guides" { // part of go, for when only text changed
					called = append(called, suite)
				}
			}
		}
	}
	slices.Sort(called)
	slices.Sort(local)
	if !slices.Equal(called, local) {
		t.Errorf("the jobs of ci.yml run  %v\nscripts/test.sh ci runs %v", called, local)
	}

	// The check that the ruleset requires waits for every other job.
	var needs, jobs []string
	for _, n := range ci.Jobs["test"].Needs.([]any) {
		needs = append(needs, n.(string))
	}
	for name := range ci.Jobs {
		if name != "test" {
			jobs = append(jobs, name)
		}
	}
	slices.Sort(needs)
	slices.Sort(jobs)
	if !slices.Equal(needs, jobs) {
		t.Errorf("the job test waits for %v, not for %v", needs, jobs)
	}
}

// Text leaves out most suites, and pages of the UI those that never see the built UI. Nothing leaves out the UI's tests, which
// read all text here, and only text leaves out the Go tests on SQLite, which read files of the editor.
func TestAChangeRunsTheSuitesItNeeds(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path string) {
		t.Helper()
		full := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		was, _ := os.ReadFile(full) // the script has to go on working
		if err := os.WriteFile(full, append(was, "# x\n"...), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	script := filepath.Join(repo, "scripts", "test.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte(read(t, "scripts/test.sh")), 0o755); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-qm", "base")
	git("branch", "base")

	for _, c := range []struct {
		name        string
		files       []string
		code, holes bool
		engines     bool // Postgres and the ADL suites
	}{
		{"guides", []string{"README.md", "docs/ludus.md", "docs/assets/a.webp", "site/build.mjs", ".github/PULL_REQUEST_TEMPLATE.md"}, false, false, false},
		{"a Course's page", []string{"starter/courses/a/start.md"}, true, false, true},
		{"the authoring rules", []string{"starter/AGENTS.md"}, true, false, true},
		{"a guide and code", []string{"docs/ludus.md", "internal/server/a.go"}, true, false, true},
		{"a file nobody knows", []string{"new"}, true, false, true},
		{"a workflow", []string{".github/workflows/ci.yml"}, true, false, true},
		{"how holes are looked for", []string{"scripts/test.sh"}, true, true, true},
		{"a new version", []string{"charts/guildhall/Chart.yaml"}, true, true, true},
		{"a Go module", []string{"go.sum"}, true, true, true},
		{"a package of the UI", []string{"web/package-lock.json"}, true, true, true},
		{"a page of the UI", []string{"web/src/App.tsx"}, true, false, false},
		{"a browser test and a guide", []string{"web/e2e/learn.e2e.ts", "docs/ludus.md"}, true, false, false},
		{"a page of the UI and code", []string{"web/src/App.tsx", "internal/server/a.go"}, true, false, true},
		{"how the UI is built", []string{"web/vite.config.ts"}, true, false, true},
		{"how the UI is embedded", []string{"web/embed.go"}, true, false, true},
		{"nothing", nil, true, false, true},
	} {
		git("checkout", "-q", "-B", "change", "base")
		for _, f := range c.files {
			write(f)
		}
		git("add", "-A")
		git("commit", "-q", "--allow-empty", "-m", c.name)
		out, err := exec.Command(script, "needed", "base").CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, out)
		}
		suites := strings.Fields(string(out))
		if code, holes := slices.Contains(suites, "go"), slices.Contains(suites, "holes"); code != c.code || holes != c.holes || !slices.Contains(suites, "site") || !slices.Contains(suites, "web") || slices.Contains(suites, "guides") == c.code {
			t.Errorf("%s runs %v", c.name, suites)
		}
		for _, suite := range []string{"go-postgres", "adl-all", "adl-postgres"} {
			if slices.Contains(suites, suite) != c.engines {
				t.Errorf("%s runs %v, and %s should be %v", c.name, suites, suite, c.engines)
			}
		}
	}
}

// What a pull request does to its own checks is on the page of its run, and what it writes there stays in its code block.
func TestAReviewerSeesWhatAChangeDoesToTheChecks(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path, text string) {
		t.Helper()
		full := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	guards := func() string {
		t.Helper()
		out, err := exec.Command(filepath.Join(repo, "scripts", "test.sh"), "guards", "base").CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return string(out)
	}
	git("init", "-q")
	write("scripts/test.sh", read(t, "scripts/test.sh"))
	write("internal/a_test.go", "package a\n\nfunc TestStays(t *testing.T) {\n}\n\nfunc TestGoes(t *testing.T) {\n}\n")
	write("internal/b_test.go", "package a\n\nfunc TestGoesWithItsFile(t *testing.T) {\n}\n")
	write("web/e2e/a.e2e.ts", "test(\"goes too\", async () => {})\n")
	write("web/src/a.tsx", "a\n")
	git("add", "-A")
	git("commit", "-qm", "base")
	git("branch", "base")

	write("web/src/a.tsx", "b\n")
	git("commit", "-qam", "a page")
	if out := guards(); !strings.Contains(out, "Nothing.") {
		t.Errorf("a change of a page alone says\n%s", out)
	}

	write(".github/workflows/ci.yml", "a\n")
	write("internal/a_test.go", "package a\n\nfunc TestStays(t *testing.T) {\n\tt.Skip(\"```later\")\n}\n")
	write("web/e2e/a.e2e.ts", "test.only(\"another\", async () => {})\n")
	git("rm", "-q", "internal/b_test.go")
	git("add", "-A")
	git("commit", "-qm", "the checks")
	out := guards()
	for _, want := range []string{"A\t.github/workflows/ci.yml", "internal/a_test.go: func TestGoes(", "internal/b_test.go: func TestGoesWithItsFile(", "web/e2e/a.e2e.ts: test(\"goes too\"", "t.Skip(\"later", "web/e2e/a.e2e.ts: test.only("} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if n := strings.Count(out, "```"); n != 6 {
		t.Errorf("%d marks of a code block, not 6, in\n%s", n, out)
	}
	if strings.Contains(out, "TestStays") {
		t.Errorf("a test that stays is listed in\n%s", out)
	}
}

// Simulate a published annotated tag without a network request. Even in a pin file, an extra edit needs the full suite.
func TestOnlyThePublishedCandidateCanSkipApplicationSuites(t *testing.T) {
	repo := t.TempDir()
	bin := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	executable := func(name, body string) {
		write(name, body)
		if err := os.Chmod(filepath.Join(repo, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	run("git", "init", "-q")
	for key, value := range map[string]string{
		"user.email": "test@example.com", "user.name": "Tester",
		"commit.gpgsign": "false", "tag.gpgsign": "false",
		"url.file://" + repo + ".insteadOf": "https://github.com/Bochlab/guildhall.git",
	} {
		run("git", "config", key, value)
	}
	executable("scripts/test.sh", read(t, "scripts/test.sh"))
	pins := []string{"SECURITY.md", "charts/guildhall/Chart.yaml", "compose.yaml", "deploy/compose_test.go", "deploy/proxmox/json/guildhall.json", "deploy/proxmox/launch.sh", "docs/install-kubernetes.md", "docs/install-proxmox.md"}
	setVersion := func(version string) {
		for _, f := range pins {
			write(f, "appVersion: v"+version+"\n")
		}
	}
	commit := func() { run("git", "add", "-A"); run("git", "commit", "-qm", "fixture") }
	setVersion("1.2.3-rc.2")
	commit()
	run("git", "branch", "base")
	setVersion("1.2.3")
	write("docs/releases/v1.2.3.md", "Release notes\n")
	commit()
	check := func(promotion bool) {
		t.Helper()
		want := run("scripts/test.sh", "needed")
		if promotion {
			want = "lint stack package guides web site holes"
		}
		got := run("scripts/test.sh", "needed", "base")
		if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	curl := func(exit string) {
		if err := os.WriteFile(filepath.Join(bin, "curl"), []byte("#!/bin/sh\nexit "+exit+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	curl("1")
	check(false)
	run("git", "tag", "-a", "v1.2.3-rc.2", "base", "-m", "candidate")
	check(false)
	curl("0")
	check(true)
	run("git", "tag", "-f", "-a", "v1.2.3-rc.2", "HEAD", "-m", "wrong commit")
	check(false)
	run("git", "tag", "-f", "-a", "v1.2.3-rc.2", "base", "-m", "candidate")
	run("git", "update-index", "--chmod=+x", "deploy/proxmox/launch.sh")
	run("git", "commit", "-qm", "mode change")
	check(false)
	for _, path := range []string{"compose.yaml", "deploy/proxmox/launch.sh", "internal/server/server.go", ".github/workflows/ci.yml", "docs/releases/v1.2.4.md"} {
		run("git", "reset", "--hard", "base")
		setVersion("1.2.3")
		write("docs/releases/v1.2.3.md", "Release notes\n")
		write(path, "appVersion: v1.2.3\nextra change\n")
		commit()
		check(false)
	}
}
