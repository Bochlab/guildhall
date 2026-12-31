package server_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const galaxyPath = "/api/ludus/galaxy/"

// A fixed registry and a GitHub tag, served entirely in memory.
func galaxyFixture(ctx context.Context, address string) ([]byte, error) {
	switch address {
	case "https://galaxy.ansible.com/api/v1/roles/?owner__username=example&name=clock":
		return []byte(`{"results":[{"name":"clock","github_user":"example","github_repo":"clock"}]}`), nil
	case "https://codeload.github.com/example/clock/tar.gz/refs/tags/1.2.3":
		return roleFixture("dependencies: []\n"), nil
	case "https://galaxy.ansible.com/api/v3/collections/example/tools/versions/1.2.3/":
		return []byte(fmt.Sprintf(`{"namespace":{"name":"example"},"collection":{"name":"tools"},"version":"1.2.3","artifact":{"sha256":"%s"},"metadata":{"dependencies":{}}}`, strings.Repeat("a", 64))), nil
	}
	return nil, errors.New("unexpected registry request")
}

func roleFixture(meta string, extra ...string) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	files := map[string]string{"meta/main.yml": meta, "tasks/main.yml": "---\n[]\n"}
	for _, path := range extra {
		files[path] = "dependencies: [example.extra]\n"
	}
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: "clock-1.2.3/" + name, Mode: 0644, Size: int64(len(body))})
		tw.Write([]byte(body))
	}
	tw.Close()
	return buf.Bytes()
}

func TestStandaloneGalaxy(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("student@example.com", false, false)
	for _, kind := range []string{"role", "collection"} {
		name := map[string]string{"role": "example.clock", "collection": "example.tools"}[kind]
		req := map[string]any{"kind": kind, "name": name, "version": "1.2.3"}
		call := func(action, cookie string) resp { return a.do("POST", galaxyPath+action, req, "Cookie", cookie) }
		if r := call("review", learner); r.status != 403 {
			t.Fatalf("learner review: %d", r.status)
		}
		if r := call("install", admin); r.status != 400 {
			t.Fatalf("unreviewed: %d", r.status)
		}
		r := call("review", admin)
		if r.status != 200 || len(fmt.Sprint(r.body["digest"])) != 64 || r.body["blocked"] != "" {
			t.Fatalf("review %s: %d %v", kind, r.status, r.body)
		}
		req["approval"] = r.body["approval"]
		if r := call("install", learner); r.status != 403 {
			t.Fatalf("learner install: %d", r.status)
		}
		if r := call("install", admin); r.status != 200 || r.body["version"] != "1.2.3" {
			t.Fatalf("install %s: %d %v", kind, r.status, r.body)
		}
		if !strings.Contains(fmt.Sprint(a.lastAudit()), "catalog.install_galaxy") {
			t.Fatal("missing install audit")
		}
		if r := call("install", admin); r.status != 409 {
			t.Fatalf("duplicate install: %d", r.status)
		}
		_, deps := a.dependencies(admin)
		d := deps[kind+" "+name]
		if d["installed"] != true || d["ludusVersion"] != "1.2.3" || d["status"] != "approved" || len(d["usedBy"].([]any)) != 0 {
			t.Fatalf("unverified %s", kind)
		}
	}
	if len(a.ludus.Installs()) != 2 {
		t.Fatal("unexpected host writes")
	}
}

func TestGalaxyRefusesChanges(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	post := func(action string, req map[string]any) resp {
		return a.do("POST", galaxyPath+action, req, "Cookie", admin)
	}
	for _, bad := range []map[string]any{
		{"kind": "role", "name": "https://hidden.example/role", "version": "1.2.3"},
		{"kind": "role", "name": "example.clock", "version": "main"},
		{"kind": "collection", "name": "example.tools", "version": ">=1.0.0"},
		{"kind": "role", "name": "--force.clock", "version": "1.2.3"},
	} {
		if r := post("review", bad); r.status != 400 {
			t.Errorf("unsafe input: %d", r.status)
		}
	}
	for _, which := range []string{"moved tag", "added dependency", "other collection", "new owner", "edited request", "expired", "access lost", "failed install"} {
		t.Run(which, func(t *testing.T) {
			req := map[string]any{"kind": "role", "name": "example.clock", "version": "1.2.3"}
			if which == "other collection" {
				req["kind"], req["name"] = "collection", "example.tools"
			}
			a.cat.GalaxyGet = galaxyFixture
			review := post("review", req)
			if review.status != 200 || review.body["approval"] == "" {
				t.Fatalf("review: %v", review.body)
			}
			req["approval"] = review.body["approval"]
			want := 409
			switch which {
			case "moved tag", "added dependency", "other collection":
				a.cat.GalaxyGet = func(ctx context.Context, url string) ([]byte, error) {
					if strings.Contains(url, "codeload") {
						if which == "moved tag" {
							return roleFixture("dependencies: []\n# new content\n"), nil
						}
						return roleFixture("dependencies: [example.extra]\n"), nil
					}
					b, err := galaxyFixture(ctx, url)
					if which == "other collection" {
						b = bytes.Replace(b, []byte(`"dependencies":{}`), []byte(`"dependencies":{"example.extra":"*"}`), 1)
					}
					return b, err
				}
			case "new owner":
				a.ludus.SetGlobalVersion("role", "example.clock", "0.9.9")
				defer a.ludus.SetGlobalVersion("role", "example.clock", "")
			case "edited request":
				req["version"] = "2.0.0"
			case "expired":
				a.offset.Add(int64(16 * time.Minute))
			case "access lost":
				a.ludus.RefuseOnce("GET", "/api/v2/ansible", "")
				want = 502
			case "failed install":
				a.ludus.FailOnce("PUT", "/api/v2/ansible/role/fromtar", "")
				want = 502
			}
			if r := post("install", req); r.status != want {
				t.Errorf("%s: got %d, want %d", which, r.status, want)
			}
			if len(a.ludus.Installs()) != 0 {
				t.Fatal("changed or failed package installed")
			}
			if _, deps := a.dependencies(admin); len(deps) != 0 {
				t.Fatal("failed request created an approval")
			}
		})
	}
}

func TestGalaxyRepairChecksReviewedBytes(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	req := map[string]any{"kind": "role", "name": "example.clock", "version": "1.2.3"}
	req["approval"] = a.do("POST", galaxyPath+"review", req, "Cookie", admin).body["approval"]
	if r := a.do("POST", galaxyPath+"install", req, "Cookie", admin); r.status != 200 {
		t.Fatal(r.status)
	}
	a.ludus.SetGlobalVersion("role", "example.clock", "9.0.0")
	_, deps := a.dependencies(admin)
	d := deps["role example.clock"]
	if d["drift"] != "differs" {
		t.Fatal("missing drift")
	}
	if pins := a.doList("GET", "/api/ludus/galaxy", admin); len(pins) != 0 {
		t.Fatal("offered a changed role to the Forge")
	}
	a.cat.GalaxyGet = func(ctx context.Context, url string) ([]byte, error) {
		if strings.Contains(url, "codeload") {
			return roleFixture("dependencies: []\n# changed\n"), nil
		}
		return galaxyFixture(ctx, url)
	}
	if r := a.install(admin, d["id"]); r.status != 409 || len(a.ludus.Installs()) != 1 {
		t.Fatalf("changed tag used during repair: %d", r.status)
	}
}

func TestGalaxyAmbiguousMetadata(t *testing.T) {
	a := newApp(t)
	a.cat.GalaxyGet = func(ctx context.Context, address string) ([]byte, error) {
		if strings.Contains(address, "codeload") {
			return roleFixture("dependencies: []\n", "a_meta/main.yml"), nil
		}
		return galaxyFixture(ctx, address)
	}
	req := map[string]any{"kind": "role", "name": "example.clock", "version": "1.2.3"}
	if r := a.do("POST", galaxyPath+"review", req, "Cookie", a.adminCookie()); r.status != 502 {
		t.Fatalf("ambiguous metadata: %d", r.status)
	}
}
