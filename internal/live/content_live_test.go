package live_test

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// TestContentFolderLive proves the Forge on a real Ludus. A Range design with its own role is uploaded and published,
// which installs the role, and launched from the Ranges page by a Trainee. A staff key from the Profile page works with the ludus CLI and is refused on the
// Trainee's Range, and a Range made with it is listed and destroyed from the Ranges page. Afterwards the
// Ludus holds exactly the users, Ranges, and roles it held before. It needs only debian-13-x64-server-template
// built, and the ludus CLI on PATH:
//
//	GUILDHALL_LIVE=1 LUDUS_URL=... LUDUS_API_KEY=... scripts/test.sh run go test -count=1 ./internal/live -v -timeout 90m -run TestContentFolderLive
//
// Deploys start one after another: started together they failed at the router clone on the test
// Ludus (docs/dev/ludus.md).
func TestContentFolderLive(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE") != "1" {
		t.Skip("live suite: set GUILDHALL_LIVE=1, LUDUS_URL, and LUDUS_API_KEY")
	}
	if _, err := exec.LookPath("ludus"); err != nil {
		t.Fatal("the ludus CLI must be on PATH")
	}
	lc := client(t)
	before := snapshot(t, lc)
	// Guildhall names a person's Ludus user guildhallp<id>, so a fresh database would take over another install's.
	for _, u := range before.users {
		if strings.HasPrefix(u, "guildhallp") {
			t.Fatalf("the Ludus user %s exists: the live stack's people would take over another Guildhall's Ludus users. Use a Ludus no other Guildhall uses.", u)
		}
	}
	for _, r := range before.deploying {
		t.Fatalf("the Range %s is deploying; the live suite starts its deploys one after another", r)
	}
	t.Cleanup(func() { leaveNothing(t, lc, before) }) // runs last, once the stack is down

	nonce := strings.ToLower(rand.Text()[:8])
	content := contentFolder(nonce)
	t.Cleanup(func() { compose(t, "down", "-v") })
	composeEnv(t, nil, "up", "-d", "--wait", "--wait-timeout", "300")
	admin := login(t)

	// Publish the Range design, which puts its role on Ludus.
	f := upload(t, admin, content)
	id := f.publish(t, admin, "design", "live-folder", "C")
	bp := blueprint(t, admin, id)
	if bp.Status != "approved" || !slices.ContainsFunc(bp.Dependencies, func(d dependency) bool {
		return d.Kind == "role" && d.Name == "guildhall.guildhall_live_marker" && d.Origin == "folder"
	}) {
		t.Fatalf("the published Range design: %+v", bp)
	}
	if !slices.Contains(roles(t, lc), "guildhall.guildhall_live_marker") {
		t.Fatal("publishing did not put the role on Ludus")
	}

	// The Admin's Range, which must run the published copy of the role.
	test := launch(t, lc, admin, id, "guildhallp1")
	logs := rangeLog(t, lc, "guildhallp1", test.ludusID)
	if !strings.Contains(logs, "Mark the live run "+nonce) {
		t.Fatalf("the deploy log does not show the folder role's task %q", "Mark the live run "+nonce)
	}
	destroyRange(t, lc, admin, test)

	// A Trainee launches it from the Ranges page.
	trainee := invite(t, admin, "trainee@guildhall.test")
	var play []struct {
		ID int64 `json:"id"`
	}
	do(t, trainee, "GET", "/api/designs", nil, &play, 200)
	if !slices.ContainsFunc(play, func(b struct {
		ID int64 `json:"id"`
	}) bool {
		return b.ID == id
	}) {
		t.Fatalf("the approved Range design is not on the Trainee's Ranges page: %+v", play)
	}
	theirs := launch(t, lc, trainee, id, "guildhallp2")

	// The Admin's staff key works with the ludus CLI and is refused on the Trainee's Range.
	var key struct{ URL, UserID, APIKey string }
	do(t, admin, "POST", "/api/me/ludus-key", nil, &key, 200)
	if key.UserID != "guildhallp1" || key.APIKey == "" {
		t.Fatalf("the Ludus key reply: user %q, key set %v", key.UserID, key.APIKey != "")
	}
	cli := func(args ...string) (string, error) {
		cmd := exec.Command("ludus", append([]string{"--url", key.URL}, args...)...)
		cmd.Env = append(os.Environ(), "LUDUS_API_KEY="+key.APIKey, "HOME="+t.TempDir())
		out, err := cmd.CombinedOutput()
		// The CLI exits 0 on some failures and prints the error instead.
		if err == nil && strings.Contains(string(out), "[ERROR]") {
			err = errors.New("the CLI printed an error")
		}
		return string(out), err
	}
	// Each command works on the key's own default Range, so a refusal on the Trainee's is Ludus saying no.
	for _, args := range [][]string{{"range", "list"}, {"range", "config", "get"}} { // not logs: the default Range never deployed
		if out, err := cli(append(args, "-r", key.UserID)...); err != nil {
			t.Fatalf("ludus %v on its own Range with the staff key: %v\n%s", args, err, out)
		}
		if out, err := cli(append(args, "-r", theirs.ludusID)...); err == nil || !strings.Contains(out, "[ERROR]") {
			t.Fatalf("ludus %v on the Trainee's Range %s with the staff key was not refused by Ludus: %v\n%s", args, theirs.ludusID, err, out)
		}
	}
	t.Logf("the staff key lists its own Ranges and is refused on %s", theirs.ludusID)

	// A Range made with that key shows on the Admin's Ranges page, not the Trainee's, and is destroyed from it.
	outside := "guildhall-live" + nonce
	made := false
	for n := ludus.MaxRangeNumber - 4; n <= ludus.MaxRangeNumber && !made; n++ {
		out, err := cli("range", "create", "-r", outside, "-n", "Guildhall live outside", "--range-number", fmt.Sprint(n))
		switch {
		case err == nil:
			made = true
		case strings.Contains(strings.ToLower(out), "range number"):
			t.Logf("range number %d refused: %s", n, strings.TrimSpace(out))
		default:
			t.Fatalf("ludus range create with the staff key: %v\n%s", err, out)
		}
	}
	if !made {
		t.Fatalf("no free range number in %d-%d", ludus.MaxRangeNumber-4, ludus.MaxRangeNumber)
	}
	type outsideRange struct{ RangeID, State, Owner string }
	listed := func(cookie string) []outsideRange {
		var list []outsideRange
		do(t, cookie, "GET", "/api/outside-ranges", nil, &list, 200)
		return slices.DeleteFunc(list, func(o outsideRange) bool { return o.RangeID != outside })
	}
	wait(t, 3*time.Minute, "the staff key's Range on the Ranges page", func() bool { return len(listed(admin)) == 1 })
	if got := listed(admin)[0]; got.Owner != "live@guildhall.test" {
		t.Fatalf("the staff key's Range: %+v", got)
	}
	if got := listed(trainee); len(got) != 0 {
		t.Fatalf("the Trainee sees the Admin's Range: %+v", got)
	}
	do(t, admin, "POST", "/api/outside-ranges/"+outside+"/destroy", nil, nil, 204)
	wait(t, 10*time.Minute, "the staff key's Range gone from Ludus", func() bool { return !slices.Contains(snapshot(t, lc).ranges, outside) })
	wait(t, 3*time.Minute, "the staff key's Range gone from the Ranges page", func() bool { return len(listed(admin)) == 0 })
	t.Logf("the staff key's Range %s was listed and destroyed from the Ranges page", outside)

	destroyRange(t, lc, trainee, theirs)
}

// contentFolder is what is uploaded: one Range design, a Debian Workstation with a role of its own whose
// task carries nonce, so the deploy log shows the copy approved in this run ran.
func contentFolder(nonce string) map[string]string {
	files := map[string]string{
		"blueprints/live-folder/blueprint.yml": `manifest_version: 1
id: live-folder
name: Live folder
description: A Debian Workstation with a role of its own, for Guildhall's live suite.
version: 1.0.0
tags: [linux, live]
config: range-config.yml
min_ludus_version: 2.3.11
`,
		"blueprints/live-folder/range-config.yml": `ludus:
  - vm_name: "{{ range_id }}-ws"
    hostname: "{{ range_id }}-ws"
    template: debian-13-x64-server-template
    vlan: 10
    ip_last_octet: 21
    ram_gb: 2
    cpus: 2
    linux: true
    roles:
      - guildhall_xrdp # the starter content's; a Linux Workstation needs it
      - guildhall.guildhall_live_marker # as Ludus names it: <author>.<role_name> from meta/main.yml
`,
		"blueprints/live-folder/guildhall.yml": `workstation:
  vm: "{{ range_id }}-ws"
  default: debian-13-x64-server-template
  allowed: [debian-13-x64-server-template]
`,
		"ansible/roles/guildhall_live_marker/meta/main.yml": `galaxy_info:
  role_name: guildhall_live_marker
  author: Guildhall
  description: Marks one run of Guildhall's live suite.
  license: MIT
  min_ansible_version: "2.15"
dependencies: []
`,
		"ansible/roles/guildhall_live_marker/tasks/main.yml": `- name: Mark the live run ` + nonce + `
  ansible.builtin.copy:
    dest: /etc/guildhall-live-marker
    content: "` + nonce + `\n"
    mode: "0644"
`,
	}
	return files
}

// upload gives the Forge files over the starter content, as one archive, and lets an Admin approve their own releases.
// A later upload names the revisions it follows, such as "blueprints/x@1".
func upload(t *testing.T, admin string, files map[string]string, follows ...string) forge {
	t.Helper()
	do(t, admin, "POST", "/api/settings", map[string]any{"rangeLimit": 2, "serverBudgetGB": 12, "maxDeploys": 3, "rangeLifetimeHours": 24, "rangeExtension": true, "secondPerson": false}, nil, 204)
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	add := func(name string, body []byte) {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range files {
		add(name, []byte(body))
	}
	starter := os.DirFS("../../starter")
	for _, top := range []string{"blueprints", "courses", "ansible"} {
		if err := fs.WalkDir(starter, top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(starter, p)
			add(p, b)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", base+"/api/forge/archives?"+url.Values{"base": follows}.Encode(), &buf)
	req.Header.Set("Cookie", admin)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var out forge
	if err := json.Unmarshal(b, &out); res.StatusCode != 200 || err != nil {
		t.Fatalf("upload: %d %s", res.StatusCode, b)
	}
	return out
}

// forge is what an upload brought.
type forge []api.Imported

// release makes a release of the newest revision of the project.
func (f forge) release(t *testing.T, admin, kind, slug string) (r api.Release) {
	t.Helper()
	i := slices.IndexFunc(f, func(x api.Imported) bool { return x.Kind == kind && x.Slug == slug })
	if i < 0 {
		t.Fatalf("the upload brought no %s %s: %+v", kind, slug, f)
	}
	do(t, admin, "POST", fmt.Sprintf("/api/forge/projects/%d/release", f[i].ProjectID), map[string]any{"base": f[i].Revision}, &r, 200)
	return r
}

// publish makes a release of the project and publishes it. It returns the Blueprint's or Course version's ID.
func (f forge) publish(t *testing.T, admin, kind, slug, rank string) int64 {
	t.Helper()
	r := f.release(t, admin, kind, slug)
	step := func(name string, body map[string]any) {
		do(t, admin, "POST", fmt.Sprintf("/api/forge/releases/%d/review/%s", r.ID, name), body, &r, 200)
	}
	if r.State != "review" {
		step("submit", map[string]any{"note": "live suite"})
	}
	step("approve", map[string]any{"digest": r.Digest, "rank": rank, "reason": "the live suite tests it next"})
	if r.State != "published" {
		t.Fatalf("%s %s is %s: %s", kind, slug, r.State, r.Problem)
	}
	return r.BlueprintID + r.CourseID // one of them is 0
}

// do calls the Guildhall API as cookie, decodes the reply into out, and fails unless it answers want.
func do(t *testing.T, cookie, method, path string, in, out any, want int) {
	t.Helper()
	status, raw := ask(t, cookie, method, path, in)
	if status != want {
		t.Fatalf("%s %s: %d, want %d: %s", method, path, status, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
}

// ask calls the Guildhall API as cookie.
func ask(t *testing.T, cookie, method, path string, in any) (int, json.RawMessage) {
	t.Helper()
	var body bytes.Buffer
	if in != nil {
		json.NewEncoder(&body).Encode(in)
	}
	req, _ := http.NewRequest(method, base+path, &body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	var raw json.RawMessage
	json.NewDecoder(res.Body).Decode(&raw)
	return res.StatusCode, raw
}

type dependency struct {
	ID                         int64
	Kind, Name, Origin, Status string
}

type blueprintRow struct {
	ID           int64
	Status       string
	Blocks       []string
	Dependencies []dependency
}

func blueprint(t *testing.T, cookie string, id int64) blueprintRow {
	t.Helper()
	var list []blueprintRow
	do(t, cookie, "GET", "/api/blueprints", nil, &list, 200)
	for _, b := range list {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("Range design %d is not on the Range designs page", id)
	return blueprintRow{}
}

// invite invites email as a Trainee and returns their session cookie.
func invite(t *testing.T, admin, email string) string {
	t.Helper()
	var inv api.InviteList
	do(t, admin, "POST", "/api/invites", api.InviteRequest{List: email}, &inv, 201)
	_, token, _ := strings.Cut(inv.People[0].URL, "#")
	b, _ := json.Marshal(map[string]string{"token": token, "password": "live-" + rand.Text()})
	res, err := http.Post(base+"/api/invite/accept", "application/json", bytes.NewReader(b))
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("accept the invite: %v %v", err, res)
	}
	for _, c := range res.Cookies() {
		if c.Name == "__Host-Http-guildhall_session" {
			return c.Name + "=" + c.Value
		}
	}
	t.Fatal("no session cookie for the Trainee")
	return ""
}

type launched struct {
	id      int64
	ludusID string
}

// launch launches the Blueprint as cookie, whose Ludus user is userID, and waits until it is deployed.
// Within a minute it checks Ludus is deploying it, so a launch failing underneath does not cost the whole wait.
func launch(t *testing.T, lc *ludus.Client, cookie string, blueprintID int64, userID string) launched {
	t.Helper()
	var r struct {
		ID int64 `json:"id"`
	}
	do(t, cookie, "POST", "/api/ranges", map[string]any{"blueprintId": blueprintID}, &r, 202)
	var l launched
	l.id = r.ID
	wait(t, 2*time.Minute, "Ludus deploying the Range of "+userID, func() bool {
		var rs []struct{ RangeID string }
		var se *ludus.StatusError
		if err := call(lc, "GET", "/ranges/accessible?userID="+userID, nil, &rs); errors.As(err, &se) && strings.Contains(se.Message, "not found") {
			state(t, cookie, l.id) // fails the test on a failed Range
			return false           // Guildhall has not made the Ludus user yet
		} else if err != nil {
			t.Fatalf("the Ranges of %s: %v", userID, err)
		}
		for _, x := range rs {
			if x.RangeID == userID {
				continue // the default Range Ludus gives every user
			}
			var r rangeInfo
			if err := call(lc, "GET", "/range?"+url.Values{"userID": {userID}, "rangeID": {x.RangeID}}.Encode(), nil, &r); err != nil {
				t.Fatalf("the Range %s: %v", x.RangeID, err)
			}
			if r.RangeState == "DEPLOYING" || r.RangeState == "SUCCESS" {
				l.ludusID = x.RangeID
			}
		}
		state(t, cookie, l.id) // fails the test on a failed Range
		return l.ludusID != ""
	})
	t.Logf("Range %d deploying in Ludus as %s", l.id, l.ludusID)
	wait(t, 40*time.Minute, fmt.Sprintf("Range %d deployed", l.id), func() bool { return state(t, cookie, l.id) == "deployed" })
	t.Logf("Range %d deployed", l.id)
	return l
}

// state returns the Range's state on the Ranges page, failing on a failed one.
func state(t *testing.T, cookie string, id int64) string {
	t.Helper()
	var list []struct {
		ID           int64
		State, Error string
	}
	do(t, cookie, "GET", "/api/ranges", nil, &list, 200)
	for _, r := range list {
		if r.ID == id {
			if r.State == "failed" {
				t.Fatalf("Range %d failed: %s", id, r.Error)
			}
			return r.State
		}
	}
	return ""
}

func destroyRange(t *testing.T, lc *ludus.Client, cookie string, l launched) {
	t.Helper()
	do(t, cookie, "POST", fmt.Sprintf("/api/ranges/%d/destroy", l.id), nil, nil, 202)
	wait(t, 15*time.Minute, fmt.Sprintf("Range %d gone", l.id), func() bool { return state(t, cookie, l.id) == "" })
	if slices.Contains(snapshot(t, lc).ranges, l.ludusID) {
		t.Fatalf("Range %d is gone from Guildhall but %s is still in Ludus", l.id, l.ludusID)
	}
	t.Logf("Range %d destroyed", l.id)
}

func rangeLog(t *testing.T, lc *ludus.Client, userID, rangeID string) string {
	t.Helper()
	var out struct{ Result string }
	if err := call(lc, "GET", "/range/logs?"+url.Values{"userID": {userID}, "rangeID": {rangeID}}.Encode(), nil, &out); err != nil {
		t.Fatalf("the deploy log of %s: %v", rangeID, err)
	}
	return out.Result
}

func wait(t *testing.T, limit time.Duration, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); !done(); time.Sleep(10 * time.Second) {
		if time.Now().After(deadline) {
			t.Fatalf("no %s in %v", what, limit)
		}
	}
}

// ludusState is what a run may leave behind: user IDs, Range IDs, and role names; and the Ranges deploying.
type ludusState struct{ users, ranges, roles, deploying []string }

func snapshot(t *testing.T, lc *ludus.Client) ludusState {
	t.Helper()
	var s ludusState
	ctx := context.Background()
	users, err := lc.Users(ctx)
	if err != nil {
		t.Fatalf("Ludus users: %v", err)
	}
	for _, u := range users {
		s.users = append(s.users, u.UserID)
	}
	rs, err := lc.AllRanges(ctx)
	if err != nil {
		t.Fatalf("Ludus Ranges: %v", err)
	}
	for _, r := range rs {
		s.ranges = append(s.ranges, r.RangeID)
		if r.RangeState == "DEPLOYING" {
			s.deploying = append(s.deploying, r.RangeID)
		}
	}
	s.roles = roles(t, lc)
	slices.Sort(s.users)
	slices.Sort(s.ranges)
	return s
}

func roles(t *testing.T, lc *ludus.Client) []string {
	t.Helper()
	var items []struct{ Name, Type string }
	if err := call(lc, "GET", "/ansible", nil, &items); err != nil {
		t.Fatalf("Ludus roles: %v", err)
	}
	var out []string
	for _, i := range items {
		if i.Type == "role" {
			out = append(out, i.Name)
		}
	}
	slices.Sort(out)
	return out
}

// leaveNothing removes every Range, user, and role the run added, then checks Ludus is as it was. With the
// stack down, Guildhall may leave only what it keeps by design: its people's Ludus users with their default
// Ranges, and approved roles. Any other new Range is one Guildhall failed to destroy.
func leaveNothing(t *testing.T, lc *ludus.Client, before ludusState) {
	now := snapshot(t, lc)
	for _, r := range now.ranges {
		if !t.Failed() && !slices.Contains(before.ranges, r) && !slices.Contains(now.users, r) { // a failed run stops before destroying
			t.Errorf("Guildhall left the Range %s on Ludus", r)
		}
	}
	for _, r := range now.ranges {
		if !slices.Contains(before.ranges, r) {
			t.Logf("removing the Range %s", r)
			if err := call(lc, "DELETE", "/range?rangeID="+url.QueryEscape(r)+"&force=true", nil, nil); err != nil {
				t.Logf("delete the Range %s: %v (waiting until it is gone)", r, err)
			}
		}
	}
	wait(t, 10*time.Minute, "Range left by the run", func() bool {
		return !slices.ContainsFunc(snapshot(t, lc).ranges, func(r string) bool { return !slices.Contains(before.ranges, r) })
	})
	for _, u := range now.users {
		if !slices.Contains(before.users, u) {
			t.Logf("removing the Ludus user %s", u)
			if err := lc.DeleteUser(context.Background(), u); err != nil {
				t.Errorf("delete the Ludus user %s: %v", u, err)
			}
		}
	}
	for _, r := range now.roles {
		if !slices.Contains(before.roles, r) {
			t.Logf("removing the role %s", r)
			if err := call(lc, "POST", "/ansible/role", map[string]any{"role": r, "action": "remove", "global": true}, nil); err != nil {
				t.Errorf("remove the role %s: %v", r, err)
			}
		}
	}
	after := snapshot(t, lc)
	if !slices.Equal(after.users, before.users) || !slices.Equal(after.ranges, before.ranges) || !slices.Equal(after.roles, before.roles) {
		t.Errorf("the run left something on Ludus:\nbefore %+v\nafter  %+v", before, after)
	} else {
		t.Log("Ludus holds what it held before the run")
	}
}
