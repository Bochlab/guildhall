package deploy_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The files these tests read are at the top of the repository.
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// composeFile is the part of a Compose file these tests read.
type composeFile struct {
	Services map[string]struct {
		Image       string
		Profiles    []string
		Ports       []string
		Environment map[string]string
		CapAdd      []string `yaml:"cap_add"`
		CapDrop     []string `yaml:"cap_drop"`
		Privileged  bool
		Devices     []string
		NetworkMode string `yaml:"network_mode"`
		Logging     struct{ Options map[string]string }
	}
}

func readCompose(t *testing.T, path string) composeFile {
	t.Helper()
	var c composeFile
	if err := yaml.Unmarshal([]byte(read(t, path)), &c); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return c
}

// Guildhall's tunnel is inside the program: it runs with every capability dropped, and nothing in the stack asks for more.
func TestNothingNeedsAPrivilege(t *testing.T) {
	c := readCompose(t, "compose.yaml")
	if got := c.Services["guildhall"].CapDrop; !slices.Equal(got, []string{"ALL"}) {
		t.Errorf("Guildhall drops %v, not every capability", got)
	}
	for name, s := range c.Services {
		if len(s.CapAdd) > 0 || len(s.Devices) > 0 || s.Privileged || s.NetworkMode != "" {
			t.Errorf("%s asks for more than a plain container: cap_add %v, devices %v, privileged %v, network_mode %q", name, s.CapAdd, s.Devices, s.Privileged, s.NetworkMode)
		}
	}
}

func TestOnlyGuildhallPublishesAPort(t *testing.T) {
	c := readCompose(t, "compose.yaml")
	for name, s := range c.Services {
		if len(s.Ports) > 0 && name != "guildhall" {
			t.Errorf("%s publishes %v", name, s.Ports)
		}
	}
}

// Without a word in .env Guildhall answers on its own machine only: what other machines reach is asked for, as the
// guide's .env does.
func TestGuildhallListensOnTheMachineAloneUntilAsked(t *testing.T) {
	for _, port := range readCompose(t, "compose.yaml").Services["guildhall"].Ports {
		if !strings.HasPrefix(port, "${GUILDHALL_BIND:-127.0.0.1}:") {
			t.Errorf("the port %s is open to other machines", port)
		}
	}
	if !strings.Contains(read(t, ".env.example"), "\nGUILDHALL_BIND=0.0.0.0\n") {
		t.Error(".env.example does not open the ports")
	}
}

// Nothing runs beside Guildhall unless a profile asks for it, not even a database.
func TestGuildhallRunsAlone(t *testing.T) {
	for name, s := range readCompose(t, "compose.yaml").Services {
		if (name == "guildhall") != (len(s.Profiles) == 0) {
			t.Errorf("%s has the profiles %v", name, s.Profiles)
		}
	}
}

// Every service rotates its log, so logs never fill the disk.
func TestEveryServiceRotatesItsLogs(t *testing.T) {
	for name, s := range readCompose(t, "compose.yaml").Services {
		if s.Logging.Options["max-size"] == "" || s.Logging.Options["max-file"] == "" {
			t.Errorf("%s: logging %+v", name, s.Logging)
		}
	}
}

// A copy a backup is tried on is fenced by .env alone: the release passes GUILDHALL_FENCED to Guildhall, off
// unless set.
func TestAFenceReachesGuildhall(t *testing.T) {
	if got := readCompose(t, "compose.yaml").Services["guildhall"].Environment["GUILDHALL_FENCED"]; got != "${GUILDHALL_FENCED:-false}" {
		t.Fatalf("GUILDHALL_FENCED in compose.yaml: %q", got)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, _ := os.ReadFile(path)
	return string(b)
}

// The release compose.yaml installs, and another one.
const (
	releaseTarget = "v0.3.0-rc.1"
	otherRelease  = "v0.0.9"
)

// releaseStep is what a step of the release workflow runs.
func releaseStep(t *testing.T, name string) string {
	t.Helper()
	var wf struct {
		Jobs map[string]struct {
			Steps []struct{ Name, Run string }
		}
	}
	if err := yaml.Unmarshal([]byte(read(t, ".github/workflows/release.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	for _, step := range wf.Jobs["release"].Steps {
		if step.Name == name {
			return step.Run
		}
	}
	t.Fatalf("release.yml has no step %q", name)
	return ""
}

// releasePinCheck runs the release workflow's own "The files name this version" step on this checkout, as a push of tag
// would.
func releasePinCheck(t *testing.T, tag string) (string, bool) {
	t.Helper()
	cmd := exec.Command("bash", "-e", "-c", releaseStep(t, "The files name this version"))
	cmd.Env = append(os.Environ(), "TAG="+tag)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// A version whose release is published is never built again, nor when GitHub does not say; one still in a draft, or not there yet, is.
func TestAPublishedReleaseIsNeverReplaced(t *testing.T) {
	step := releaseStep(t, "This version is not out yet")
	for gh, builds := range map[string]bool{"echo false": false, "echo true": true, "echo release not found >&2; exit 1": true, "echo HTTP 502 >&2; exit 1": false} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\n"+gh+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "-e", "-c", step)
		cmd.Env = append(os.Environ(), "TAG="+releaseTarget, "PATH="+dir+":"+os.Getenv("PATH"))
		if out, err := cmd.CombinedOutput(); (err == nil) != builds {
			t.Errorf("gh answers %q: %v %s", gh, err, out)
		}
	}
}

func TestTheReleasePinsNameTheReleaseTarget(t *testing.T) {
	if out, ok := releasePinCheck(t, releaseTarget); !ok {
		t.Fatalf("a %s tag would be refused: %s", releaseTarget, out)
	}
	if out, ok := releasePinCheck(t, otherRelease); ok {
		t.Fatalf("a %s tag would pass the pin check of a %s tree: %s", otherRelease, releaseTarget, out)
	}
}

// The guides name no release but the one this tree installs.
func TestTheGuidesLinkOnlyTheReleaseTarget(t *testing.T) {
	tag := regexp.MustCompile("Bochlab/guildhall/(?:releases/download/|releases/tag/|blob/|tree/)?(v\\d+\\.\\d+\\.\\d+[^/)\\s]*)")
	for _, doc := range []string{"README.md", "docs/install-docker.md", "docs/install-kubernetes.md", "docs/install-linux.md", "docs/install-proxmox.md"} {
		for _, m := range tag.FindAllStringSubmatch(read(t, doc), -1) {
			if m[1] != releaseTarget {
				t.Errorf("%s links %s, not %s", doc, m[1], releaseTarget)
			}
		}
	}
}

// render runs the real docker compose config in dir with only these variables, none of the host's. DOCKER_CONFIG is where
// Docker may keep Compose itself.
func render(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := compose(t, dir, args...)
	if err != nil {
		t.Fatalf("docker compose %v: %v\n%s", args, err, out)
	}
	return out
}

func compose(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("no docker")
	}
	cmd := exec.Command("docker", append([]string{"compose"}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "DOCKER_CONFIG=" + cmp.Or(os.Getenv("DOCKER_CONFIG"), os.Getenv("HOME")+"/.docker")}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// yamlAfter is the first yaml block after marker in docs/proxy.md.
func yamlAfter(t *testing.T, marker string) string {
	t.Helper()
	doc := read(t, "docs/proxy.md")
	i := strings.Index(doc, marker)
	if i < 0 {
		t.Fatalf("docs/proxy.md has no %q", marker)
	}
	j := strings.Index(doc[i:], "```yaml\n")
	k := strings.Index(doc[i+j+8:], "```")
	return doc[i+j+8 : i+j+8+k]
}

// .env.example, every empty value filled as the operator would, renders with the release's compose.yaml and nothing
// from the host: it names every variable Compose requires.
func TestTheFilledTemplateRenders(t *testing.T) {
	dir := t.TempDir()
	filled := regexp.MustCompile("(?m)^([A-Z0-9_]+)=$").ReplaceAllString(read(t, ".env.example"), "${1}=Filled-1")
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(filled), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(read(t, "compose.yaml")), 0o644); err != nil {
		t.Fatal(err)
	}
	render(t, dir, "config", "-q")
}

// Behind a documented proxy Guildhall publishes no port of its own, never plain HTTP around the proxy: the proxy serves
// Guildhall and the publisher site, on 443 and 8444.
func TestBehindTheProxyOnlyTheProxyPublishes(t *testing.T) {
	for _, proxy := range []string{"Traefik", "Caddy"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("GUILDHALL_URL=https://guildhall.example.com\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(read(t, "compose.yaml")), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "compose.override.yaml"), []byte(yamlAfter(t, "### "+proxy)), 0o644); err != nil {
			t.Fatal(err)
		}
		var c struct {
			Services map[string]struct {
				Ports []struct{ Target, Published any }
			}
		}
		if err := json.Unmarshal([]byte(render(t, dir, "config", "--format", "json")), &c); err != nil {
			t.Fatal(err)
		}
		ports := func(service string) map[string]bool {
			got := map[string]bool{}
			for _, p := range c.Services[service].Ports {
				got[fmt.Sprint(p.Published)+":"+fmt.Sprint(p.Target)] = true
			}
			return got
		}
		if got := ports("guildhall"); len(got) != 0 {
			t.Errorf("%s: Guildhall publishes %v", proxy, got)
		}
		if p := ports(strings.ToLower(proxy)); !p["443:443"] && !p["443:8443"] || !p["8444:8444"] {
			t.Errorf("%s publishes %v", proxy, p)
		}
	}
}

// The profile runs a Postgres beside Guildhall, which waits for it, and publishes no port of it. It gives Guildhall its
// URL, and nothing starts without the password, so nobody who asked for a Postgres gets a SQLite file. An address of one's
// own wins, and a password alone, such as one of another project in the shell, changes nothing.
func TestThePostgresProfileGivesGuildhallItsURL(t *testing.T) {
	for _, c := range []struct {
		env, url string
		services []string
	}{
		{"", "", []string{"guildhall"}},
		{"COMPOSE_PROFILES=postgres\nPOSTGRES_PASSWORD=x1\n", "postgres://guildhall:x1@postgres:5432/guildhall", []string{"guildhall", "postgres"}},
		{"POSTGRES_PASSWORD=x1\n", "", []string{"guildhall"}},
		{"DATABASE_URL=postgres://a:b@db.example.com/c\n", "postgres://a:b@db.example.com/c", []string{"guildhall"}},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(c.env), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(read(t, "compose.yaml")), 0o644); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Services map[string]struct {
				Ports       []any
				Environment map[string]string
				DependsOn   map[string]struct{ Condition string } `json:"depends_on"`
			}
		}
		if err := json.Unmarshal([]byte(render(t, dir, "config", "--format", "json")), &got); err != nil {
			t.Fatal(err)
		}
		app := got.Services["guildhall"]
		if s := slices.Sorted(maps.Keys(got.Services)); !slices.Equal(s, c.services) || app.Environment["DATABASE_URL"] != c.url {
			t.Errorf("%q: services %v, DATABASE_URL %q", c.env, s, app.Environment["DATABASE_URL"])
		}
		if len(c.services) == 2 && (app.DependsOn["postgres"].Condition != "service_healthy" || len(got.Services["postgres"].Ports) != 0) {
			t.Errorf("Guildhall waits for %v; Postgres publishes %v", app.DependsOn, got.Services["postgres"].Ports)
		}
	}
}

func TestThePostgresProfileNeedsAPassword(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("COMPOSE_PROFILES=postgres\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(read(t, "compose.yaml")), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := compose(t, dir, "config", "-q"); err == nil || !strings.Contains(out, "set POSTGRES_PASSWORD in .env") {
		t.Errorf("a Postgres without a password: %v %s", err, out)
	}
}

// A checkout that names its image runs the image built there.
func TestACheckoutRunsItsOwnImage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("GUILDHALL_IMAGE=guildhall:dev\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(read(t, "compose.yaml")), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(render(t, dir, "config", "--images")); got != "guildhall:dev" {
		t.Errorf("a checkout runs %q", got)
	}
}

// Ludus is entered on the page, so Compose starts without it.
func TestComposeStartsWithoutLudus(t *testing.T) {
	for name, v := range readCompose(t, "compose.yaml").Services["guildhall"].Environment {
		if strings.HasPrefix(name, "LUDUS_") && v != "${"+name+":-}" {
			t.Errorf("%s: %s", name, v)
		}
	}
}

// The release takes a tag whose files CI passed on a pull request, however that was merged, and no other.
func TestTheReleaseKnowsWhatCIPassed(t *testing.T) {
	step := releaseStep(t, "CI passed on these files")
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	const merge = "git merge -q --no-ff --no-edit pr"
	for name, c := range map[string]struct {
		merge         string // makes main of the pull request's branch
		want          bool
		pulls, checks string // what GitHub answers, when not a merged pull request that passed
	}{
		"merged":              {merge: merge, want: true},
		"squashed":            {merge: "git merge -q --squash pr && git commit -qm squashed", want: true},
		"rebased":             {merge: "git cherry-pick main..pr >/dev/null", want: true},
		"never merged":        {merge: merge, pulls: `[{"merged_at":null,"base":{"ref":"main"},"head":{"sha":"HEAD"}}]`},
		"merged elsewhere":    {merge: merge, pulls: `[{"merged_at":"2027-01-01T00:00:00Z","base":{"ref":"side"},"head":{"sha":"HEAD"}}]`},
		"failed":              {merge: merge, checks: `{"check_runs":[{"conclusion":"failure","app":{"slug":"github-actions"}}]}`},
		"another app's check": {merge: merge, checks: `{"check_runs":[{"conclusion":"success","app":{"slug":"someone"}}]}`},
		"changed on its way":  {merge: "git merge -q --no-ff --no-edit pr && echo more >>file && git commit -qam more"},
		"on another branch":   {merge: "git switch -qc side && git merge -q --no-ff --no-edit pr"},
		"with another change": {merge: "git commit -q --allow-empty -m x && echo other >other && git add other && git commit -qm other && git merge -q --no-ff --no-edit pr"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			sh := func(dir, script string, env ...string) (string, error) {
				cmd := exec.Command("bash", "-euo", "pipefail", "-c", script)
				cmd.Dir = dir
				cmd.Env = append([]string{"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1",
					"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com"}, env...)
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			// gh here answers as GitHub does and takes the step's own filter: the commit's pull request, and the checks of the
			// pull request's last commit.
			fake := `#!/bin/bash
head=$(cat "$HOME/head")
case "$2" in
*/pulls) cat "$HOME/pulls" ;;
*/$head/check-runs*) cat "$HOME/checks" ;;
*) echo '{"check_runs":[]}' ;;
esac | sed "s/HEAD/$head/" | jq -r "$4"
`
			pulls, checks := cmp.Or(c.pulls, `[{"merged_at":"2027-01-01T00:00:00Z","base":{"ref":"main"},"head":{"sha":"HEAD"}}]`), cmp.Or(c.checks, `{"check_runs":[{"conclusion":"success","app":{"slug":"github-actions"}}]}`)
			if err := os.WriteFile(filepath.Join(dir, "pulls"), []byte(pulls), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "checks"), []byte(checks), 0o644); err != nil {
				t.Fatal(err)
			}
			os.Mkdir(filepath.Join(dir, "bin"), 0o755)
			if err := os.WriteFile(filepath.Join(dir, "bin/gh"), []byte(fake), 0o755); err != nil {
				t.Fatal(err)
			}
			if out, err := sh(dir, `git init -q -b main origin && cd origin && git config uploadpack.allowAnySHA1InWant true
				echo one >file && git add . && git commit -qm one && git switch -qc pr && echo two >file && git commit -qam two && echo three >file && git commit -qam three
				git rev-parse HEAD >../head && git switch -q main && `+c.merge+` && git branch -D pr >/dev/null
				cd .. && git clone -q "file://$PWD/origin" checkout`); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			out, err := sh(dir, "cd checkout && "+step, "GITHUB_REPOSITORY=example/guildhall", "TAG=v1.0.0")
			if (err == nil) != c.want {
				t.Errorf("taken: %v, want %v\n%s", err == nil, c.want, out)
			}
		})
	}
}
