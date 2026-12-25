package server_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	win11   = "win11-22h2-x64-enterprise-template"
	win2022 = "win2022-server-x64-template"
	wsVM    = "{{ range_id }}-client"
)

// templateOf returns the template of the VM named vm in a range config.
func templateOf(t *testing.T, config, vm string) string {
	t.Helper()
	var c struct {
		Ludus []struct {
			VMName   string `yaml:"vm_name"`
			Template string
		}
	}
	if err := yaml.Unmarshal([]byte(config), &c); err != nil {
		t.Fatal(err)
	}
	for _, v := range c.Ludus {
		if v.VMName == vm {
			return v.Template
		}
	}
	t.Fatalf("no VM %s in %s", vm, config)
	return ""
}

func TestATraineeLaunchesAnApprovedBlueprintFromTheRangesPage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// ad-basic lets the Trainee pick a second Workstation system.
	a.editContent(map[string]func(string) string{
		"blueprints/ad-basic/guildhall.yml": func(s string) string {
			return strings.Replace(s, "allowed: ["+win11+"]", "allowed: ["+win11+", "+win2022+"]", 1)
		},
	})
	admin := a.adminCookie()
	bs := a.submitted(admin)
	ad, kali := bs["ad-basic"], bs["kali-desktop"]
	test := a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "C"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(test)), nil, "Cookie", admin)
	a.waitGone(admin, test)
	trainee := a.addPerson("trainee@example.com", false, false) // person 2, never launched

	// Only Approved Blueprints, with no Dependencies.
	status, pg := a.bySlug(trainee, "/api/designs")
	if status != 200 || len(pg) != 1 || pg["ad-basic"] == nil {
		t.Fatalf("the Ranges page: %d %v", status, pg)
	}
	got := pg["ad-basic"]
	w := got["workstation"].(map[string]any)
	if got["rank"] != "C" || got["ramGB"] != ad["ramGB"] || len(got["vms"].([]any)) != len(ad["vms"].([]any)) ||
		w["default"] != win11 || !slices.Equal(toStrings(w["allowed"]), []string{win11, win2022}) {
		t.Fatalf("the card on the Ranges page: %v", got)
	}
	if deps := got["dependencies"].([]any); len(deps) != 0 || got["rangeConfig"] != "" || got["submittedBy"] != "" {
		t.Fatalf("the Ranges page shows a Trainee Dependencies or a range config: %v", got)
	}

	// A Candidate cannot be launched by a Trainee, nor a system outside the allowed list.
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee); r.status != 404 {
		t.Fatalf("a Trainee launched a Candidate: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": ad["id"], "workstation": "kali-x64-desktop-template"}, "Cookie", trainee); r.status != 400 {
		t.Fatalf("launch with a system not allowed: %d %v", r.status, r.body)
	}

	id := a.launch(trainee, map[string]any{"blueprintId": ad["id"], "workstation": win2022})["id"].(float64)
	a.waitState(trainee, id, "deploying")
	if u, ok := a.ludus.User("guildhallp2"); !ok || u.IsAdmin {
		t.Fatalf("the Trainee's Ludus user: %+v %v", u, ok)
	}
	if got := templateOf(t, rangeOf(t, a.ludus, "guildhallp2").Config, wsVM); got != win2022 {
		t.Fatalf("Workstation template in the Range config: %s", got)
	}
}

// Ludus refuses a range config whose domain VMs share the first 15 characters of their hostnames once
// {{ range_id }} is filled in, as Windows truncates the name to that (ludus-api/yaml_validate.go, Ludus 2.3.11).
// Blueprints write hostnames such as {{ range_id }}-DC01-2022, so Guildhall's range IDs must stay short.
func TestAdBasicLaunchesWithWindowsHostnamesLudusAccepts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.launch(admin, map[string]any{"blueprintId": a.submitted(admin)["ad-basic"]["id"]}) // a test deploy
	var r struct{ id, config string }
	eventually(t, "a deploy to start", func() bool {
		for id, x := range a.ludus.Ranges() {
			if x.RangeState == "DEPLOYING" {
				r.id, r.config = id, x.Config
			}
		}
		return r.id != ""
	})
	var cfg struct {
		Ludus []struct {
			Hostname string
			Domain   struct{ FQDN string }
		}
	}
	if err := yaml.Unmarshal([]byte(r.config), &cfg); err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, vm := range cfg.Ludus {
		if vm.Domain.FQDN == "" {
			continue
		}
		name := regexp.MustCompile(`{{\s*range_id\s*}}`).ReplaceAllString(vm.Hostname, r.id)
		name = name[:min(15, len(name))]
		if other, ok := seen[name]; ok {
			t.Fatalf("range %s: %s and %s are both %q in their first 15 characters", r.id, other, vm.Hostname, name)
		}
		seen[name] = vm.Hostname
	}
	if len(seen) < 2 {
		t.Fatalf("ad-basic has no two domain VMs: %s", r.config)
	}
}

// Someone made a Ludus admin since Guildhall made it is not acted for: the launch fails, and says why.
func TestAUserMadeALudusAdminLaunchesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "C"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	trainee := a.addPerson("trainee@example.com", false, false) // person 2
	first := a.launch(trainee, map[string]any{"blueprintId": ad["id"]})["id"].(float64)
	a.waitState(trainee, first, "deploying")
	a.ludus.RemoveUser("guildhallp2")
	a.ludus.AddUser("guildhallp2", true)
	ranges := len(a.ludus.Ranges())
	second := a.launch(trainee, map[string]any{"blueprintId": ad["id"]})["id"].(float64)
	if r := a.waitState(trainee, second, "failed"); !strings.Contains(fmt.Sprint(r["error"]), "Ludus admin") {
		t.Fatalf("the Range failed with %v", r["error"])
	}
	if n := len(a.ludus.Ranges()); n != ranges {
		t.Fatalf("%d Ranges on Ludus, not %d", n, ranges)
	}
}
