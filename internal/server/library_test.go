package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRangeLibrary(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	a.ludus.FailBuild("test-image")
	a.ludus.SetGlobalVersion("role", "lae.proxmox", "2.0.1")
	a.ludus.AddGlobalRole("manual")
	a.ludus.SetGlobalVersion("collection", "https://hidden.example/private", "9.9.9")
	a.ludus.SetGlobalVersion("role", "redacted", "https://hidden.example/token")
	const path = "/api/ludus/library"
	n := len(a.ludus.Calls())
	r := a.do("GET", path, nil, "Cookie", admin)
	if r.status != 200 {
		t.Fatalf("read library: %d", r.status)
	}
	data, _ := json.Marshal(r.body)
	if strings.Contains(string(data), "hidden.example") || len(r.body["dependencies"].([]any)) != 0 {
		t.Fatal("discovery leaked a URL or created a dependency")
	}
	seen := map[string]string{}
	for _, row := range r.body["items"].([]any) {
		x := row.(map[string]any)
		seen[x["name"].(string)+" "+x["scope"].(string)] = x["version"].(string) + x["build"].(string)
	}
	for k, v := range map[string]string{"manual global": "", "redacted global": "", "lae.proxmox global": "2.0.1", "lae.proxmox personal": "1.0.0", "test-image global": "not built"} {
		if got, ok := seen[k]; !ok || got != v {
			t.Errorf("missing or incorrect %s", k)
		}
	}
	calls := map[string]int{}
	for _, c := range a.ludus.Calls()[n:] {
		calls[c.Path]++
		if c.Method != "GET" || calls[c.Path] > 1 {
			t.Fatalf("unexpected %s %s", c.Method, c.Path)
		}
	}
	r = a.do("GET", path+"/offers", nil, "Cookie", admin)
	data, _ = json.Marshal(r.body)
	if r.status != 200 || strings.Contains(string(data), "hidden.example") || !strings.Contains(string(data), "training-labs") || !strings.Contains(string(data), "windows-training") {
		t.Fatal("missing or unsafe source offers")
	}
	a.ludus.RefuseOnce("GET", "/api/v2/ansible", "")
	r = a.do("GET", path, nil, "Cookie", admin)
	if r.status != 502 || !strings.Contains(r.body["error"].(string), "access") {
		t.Fatalf("expired access: %d %v", r.status, r.body)
	}
	a.ludus.FailOnce("GET", "/api/v2/templates/status", "")
	if r = a.do("GET", path, nil, "Cookie", admin); r.status != 502 {
		t.Fatalf("partial snapshot: %d", r.status)
	}
}

func TestReviewTemplateBeforeBuilding(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	const base = "/api/ludus/library/templates/"
	pack := func(name string) []byte {
		return []byte("source \"proxmox-iso\" \"vm\" {\n vm_name = \"" + name + "\"\n}\n")
	}
	send := func(action, approval string, raw []byte) resp {
		req, _ := http.NewRequest("POST", a.url+base+action, bytes.NewReader(raw))
		req.Header.Set("Cookie", admin)
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("X-Guildhall-Review", approval)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := resp{status: res.StatusCode}
		json.NewDecoder(res.Body).Decode(&out.body)
		return out
	}
	post := func(action, approval, name string) resp {
		return send(action, approval, pack(name))
	}
	const name = "office-x64-template"
	for _, extra := range []string{"setup.bin", "../escape", "setup.sh", "second.pkr.hcl"} {
		body := map[string]string{"setup.bin": "\x00", "setup.sh": "# hidden \u202e text"}[extra]
		raw := zipOf(t, map[string]string{"office.pkr.hcl": string(pack(name)), extra: body})
		if r := send("review", "", []byte(raw)); r.status != 400 {
			t.Errorf("unsafe archive with %s returned %d", extra, r.status)
		}
	}
	raw := zipOf(t, map[string]string{"lab/office.pkr.hcl": string(pack(name)), "lab/scripts/setup.sh": "echo ready"})
	if r := send("review", "", []byte(raw)); r.status != 200 || len(r.body["files"].([]any)) != 2 {
		t.Fatal("missing files in review", r.status)
	}
	review := func() string {
		r := post("review", "", name)
		if r.status != 200 || r.body["name"] != name || len(r.body["files"].([]any)) != 1 {
			t.Fatalf("review %d %v", r.status, r.body)
		}
		return r.body["approval"].(string)
	}
	if r := post("approve", review(), "changed-template"); r.status != 409 {
		t.Fatal("changed package", r.status)
	}
	token := review()
	a.offset.Add(int64(16 * time.Minute))
	if r := post("approve", token, name); r.status != 409 {
		t.Fatal("expired review", r.status)
	}
	token = review()
	a.ludus.AddTemplate(name)
	if r := post("approve", token, name); r.status != 409 {
		t.Fatal("new external copy", r.status)
	}
	if _, deps := a.dependencies(admin); len(deps) != 0 {
		t.Fatal("unconfirmed package saved")
	}
	const fresh = "another-x64-template"
	r := post("review", "", fresh)
	token = r.body["approval"].(string)
	r = post("approve", token, fresh)
	if r.status != 200 {
		t.Fatal("approve", r.status)
	}
	if _, exists := a.ludus.TemplateState(fresh); exists {
		t.Fatal("approval ran host code")
	}
	if r := post("approve", token, fresh); r.status != 409 {
		t.Fatal("reused review", r.status)
	}
	if r := a.install(admin, r.body["id"]); r.status != 204 {
		t.Fatal("install", r.status, r.body)
	}
	if state, _ := a.ludus.TemplateState(fresh); state != "building" {
		t.Fatal("build did not start", state)
	}
}

// A built VM without a visible recipe gets a name-based OS from Ludus.
// Its fallback for commando-vm-template is Linux, so it would wait for SSH.
func TestCommandoUsesWindows(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	a.ludus.AddTemplate("commando-vm-template")
	req := map[string]string{"kind": "design", "slug": "operators", "title": "Operators", "template": "commando-vm-template"}
	id := a.must(201, a.do("POST", "/api/forge/projects", req, "Cookie", admin))["projectId"]
	path := fmt.Sprintf("/api/forge/projects/%v", id)
	project := func() map[string]any { return a.must(200, a.do("GET", path, nil, "Cookie", admin)) }
	if got := sliceOf(project()["problems"]); len(got) != 0 {
		t.Errorf("new Commando draft: %v", got)
	}
	get, _ := http.NewRequest("GET", a.url+path+"/files/1/blueprints/operators/range-config.yml", nil)
	get.Header.Set("Cookie", admin)
	res, err := http.DefaultClient.Do(get)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || !bytes.Contains(b, []byte("windows:")) || bytes.Contains(b, []byte("linux:")) {
		t.Error("new draft would not use WinRM")
	}
	const bad = "ludus:\n  - {vm_name: server, hostname: server, template: commando-vm-template, linux: true, vlan: 10, ip_last_octet: 10, ram_gb: 2, cpus: 2}\n"
	save := func(config string) {
		a.must(200, a.save(admin, id, map[string]string{"blueprints/operators/range-config.yml": config}))
	}
	save(bad)
	probs := sliceOf(project()["problems"])
	if len(probs) != 1 || probs[0].(map[string]any)["field"] != "ludus/0/system" || !strings.Contains(fmt.Sprint(probs), "Windows") {
		t.Errorf("Linux selection needs an actionable Check: %v", probs)
	}
	release := func(revision int) resp {
		return a.do("POST", path+"/release", map[string]any{"base": revision}, "Cookie", admin)
	}
	if r := release(2); r.status != 422 {
		t.Errorf("Linux draft reached release: %d", r.status)
	}
	save(strings.Replace(bad, "linux: true", "windows: {sysprep: false}", 1))
	if got := sliceOf(project()["problems"]); len(got) != 0 {
		t.Errorf("corrected draft: %v", got)
	}
	rel := a.must(200, release(3))
	run := a.must(202, a.testUnit(admin, rel["id"], ""))["id"].(float64)
	a.waitState(admin, run, "deploying")
	cfg := a.ludus.Ranges()[a.deployingRange()].Config
	if !strings.Contains(cfg, "windows:") || strings.Contains(cfg, "linux: true") {
		t.Error("wrong guest system sent to Ludus")
	}
	a.deployed(admin, run)
}
