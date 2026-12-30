package server_test

import (
	"encoding/json"
	"strings"
	"testing"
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
