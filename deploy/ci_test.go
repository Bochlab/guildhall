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
	setup := regexp.MustCompile(`^(sudo apt-get |docker buildx create |sudo loginctl enable-linger |echo "commits=|suites=\$\(scripts/test\.sh needed )`)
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

// Only text leaves suites out, and never the UI's tests, which read all of it.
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
	}{
		{"guides", []string{"README.md", "docs/ludus.md", "docs/assets/a.webp", "site/build.mjs", ".github/PULL_REQUEST_TEMPLATE.md"}, false, false},
		{"a Course's page", []string{"starter/courses/a/start.md"}, true, false},
		{"the authoring rules", []string{"starter/AGENTS.md"}, true, false},
		{"a guide and code", []string{"docs/ludus.md", "internal/server/a.go"}, true, false},
		{"a file nobody knows", []string{"new"}, true, false},
		{"a workflow", []string{".github/workflows/ci.yml"}, true, false},
		{"how holes are looked for", []string{"scripts/test.sh"}, true, true},
		{"a new version", []string{"charts/guildhall/Chart.yaml"}, true, true},
		{"a Go module", []string{"go.sum"}, true, true},
		{"a package of the UI", []string{"web/package-lock.json"}, true, true},
		{"nothing", nil, true, false},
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
	}
}
