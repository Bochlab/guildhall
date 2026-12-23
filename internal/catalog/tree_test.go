package catalog

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// A pure rule, tested directly: a role's change must make a new version of
// the Blueprints that use it, and only of those.
func TestARoleChangeMakesNewBlueprintVersions(t *testing.T) {
	content := func(task string) fstest.MapFS {
		bp := func(id, roles string) map[string]*fstest.MapFile {
			return map[string]*fstest.MapFile{
				"blueprints/" + id + "/blueprint.yml":    {Data: []byte("id: " + id + "\nname: X\nversion: 1.0.0\nconfig: range-config.yml\n")},
				"blueprints/" + id + "/range-config.yml": {Data: []byte("ludus:\n  - vm_name: a\n    hostname: a\n    template: t\n    vlan: 10\n    ip_last_octet: 10\n    ram_gb: 1\n    cpus: 1\n    roles: [" + roles + "]\n")},
			}
		}
		fs := fstest.MapFS{"ansible/roles/r1/tasks/main.yml": {Data: []byte(task)}}
		for _, m := range []map[string]*fstest.MapFile{bp("uses", "r1"), bp("plain", "")} {
			for k, v := range m {
				fs[k] = v
			}
		}
		return fs
	}
	digests := func(task string) map[string]string {
		s, err := parseTree(content(task))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, b := range s.blueprints {
			out[b.Slug] = b.Digest
		}
		return out
	}
	before, after := digests("- debug: {msg: one}"), digests("- debug: {msg: two}")
	if before["uses"] == after["uses"] {
		t.Fatal("the Range design using the changed role kept its version")
	}
	if before["plain"] != after["plain"] {
		t.Fatal("a Range design not using the role got a new version")
	}
}

// Roles get the name Ludus installs them under, and a range config must use that name: Ludus 2.3.11
// refused a deploy that named an uploaded role by its folder.
func TestRolesAreNamedAsLudusNamesThem(t *testing.T) {
	fs := fstest.MapFS{
		"ansible/roles/plain/tasks/main.yml": {Data: []byte("- debug: {}")},
		"ansible/roles/spaced/meta/main.yml": {Data: []byte("galaxy_info:\n  author: Jane Doe\n")},
		"ansible/roles/ns/meta/main.yml":     {Data: []byte("galaxy_info:\n  author: someone\n  namespace: acme\n  role_name: web\n")},
		"blueprints/b/blueprint.yml":         {Data: []byte("id: b\nname: B\nversion: 1.0.0\nconfig: c.yml\n")},
		"blueprints/b/c.yml":                 {Data: []byte("ludus:\n  - vm_name: a\n    hostname: a\n    template: t\n    vlan: 10\n    ip_last_octet: 10\n    ram_gb: 1\n    cpus: 1\n    roles: [plain, spaced, acme.web]\n")},
	}
	s, err := parseTree(fs)
	if err != nil {
		t.Fatal(err)
	}
	var roles []string
	for _, d := range s.deps {
		if d.Kind == "role" {
			roles = append(roles, d.Name)
		}
	}
	if want := []string{"acme.web", "plain", "spaced"}; !slices.Equal(roles, want) {
		t.Fatalf("roles %v, want %v", roles, want)
	}
	if len(s.blueprints[0].deps) != 5 { // three roles, template t, and the router
		t.Fatalf("Range design Dependencies: %v", s.blueprints[0].deps)
	}

	fs["blueprints/b/c.yml"] = &fstest.MapFile{Data: []byte("ludus:\n  - vm_name: a\n    hostname: a\n    template: t\n    vlan: 10\n    ip_last_octet: 10\n    ram_gb: 1\n    cpus: 1\n    roles: [ns]\n")}
	if _, err := parseTree(fs); err == nil || !strings.Contains(err.Error(), `uses the role "ns", which Ludus installs as "acme.web"`) {
		t.Fatalf("a role named by its folder: %v", err)
	}
}

func TestRAMGBSumsEveryVMWithTheRouterDefault(t *testing.T) {
	for config, want := range map[string]float64{
		"ludus:\n  - vm_name: a\n    ram_gb: 4\n  - vm_name: b\n    ram_gb: 1.5\n": 7.5, // router defaults to 2
		"router:\n  ram_gb: 1\nludus:\n  - vm_name: a\n    ram_gb: 8\n":            9,
	} {
		if got, err := RAMGB(config); err != nil || got != want {
			t.Errorf("RAMGB(%q) = %v, %v; want %v", config, got, err, want)
		}
	}
}
