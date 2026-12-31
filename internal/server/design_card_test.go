package server_test

import (
	"fmt"
	"testing"
)

// The Forge's list says of each Range design what it takes and what uses it: of a draft too, and of nothing it cannot read.
func TestTheForgeListsWhatADesignTakes(t *testing.T) {
	t.Parallel()
	d := newDrill(t) // its Scenario starts from kali-desktop
	card := func(slug string) map[string]any {
		t.Helper()
		for _, x := range sliceOf(d.must(200, d.do("GET", "/api/forge", nil, "Cookie", d.admin))["projects"]) {
			if x := x.(map[string]any); x["slug"] == slug {
				c, _ := x["design"].(map[string]any)
				return c
			}
		}
		t.Fatalf("no project %s", slug)
		return nil
	}
	c := card("kali-desktop")
	if c["vms"] != 2.0 || c["ram"].(float64) <= 0 || c["courses"] != 0.0 || c["scenarios"] != 1.0 || len(sliceOf(c["templates"])) != 1 {
		t.Fatalf("a published design: %v", c)
	}
	if by := c["by"].(map[string]any); by["email"] != "admin@example.com" {
		t.Errorf("saved by %v", by)
	}
	d.publicCourse(d.admin, "one-flag", oneFlagCourse())
	if c := card("kali-desktop"); c["courses"] != 1.0 {
		t.Errorf("used by %v Courses", c["courses"])
	}
	// A draft counts as it was saved last, and one that cannot be read has no card.
	id := d.must(201, d.do("POST", "/api/forge/projects", map[string]any{"kind": "design", "slug": "small", "title": "Small"}, "Cookie", d.admin))["projectId"]
	files := d.must(200, d.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", d.admin))
	first := card("small")
	if first == nil || first["blueprintId"] != nil || first["vms"].(float64) < 1 {
		t.Errorf("a new draft: %v of %v", first, files["files"])
	}
	const config = "blueprints/small/range-config.yml"
	d.must(200, d.save(d.admin, id, map[string]string{config: "ludus:\n  - vm_name: a\n    hostname: a\n    template: debian-12-x64-server-template\n    vlan: 10\n    ip_last_octet: 11\n    ram_gb: 3\n    cpus: 1\n    linux: true\n"}))
	if c := card("small"); c["ram"].(float64) < 3 || len(sliceOf(c["templates"])) != 1 || sliceOf(c["templates"])[0] != "debian-12-x64-server-template" {
		t.Errorf("the draft after a save: %v", c)
	}
	d.must(200, d.save(d.admin, id, map[string]string{config: "ludus: [\n"}))
	if c := card("small"); c["vms"] != nil && c["vms"] != 0.0 {
		t.Errorf("a draft nobody can read: %v", c)
	}
	if card("one-flag") != nil {
		t.Error("a Course has the card of a design")
	}
}
