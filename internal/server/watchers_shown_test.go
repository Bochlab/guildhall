package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// shownTo sets whether participants are shown who watches, as an Admin.
func (a *app) shownTo(admin string, shown bool) {
	a.t.Helper()
	a.must(204, a.do("POST", "/api/settings/watchers", map[string]any{"shown": shown}, "Cookie", admin))
}

// An Admin has participants no longer shown who watches their screen. Then nothing the participant's pages are sent names
// them, at once and on pages that are open. Whoever takes control or connects is named all the same.
func TestAnAdminHidesWhoOnlyWatches(t *testing.T) {
	t.Parallel()
	l := newLiveSeat(t)
	learn := strings.Replace(l.path, "teach", "learn", 1)
	named := func(want ...string) {
		t.Helper()
		x := l.see(l.alex, learn)
		var got []string
		for _, w := range sliceOf(x["watchers"]) {
			got = append(got, w.(map[string]any)["does"].(string))
		}
		if !slices.Equal(got, want) {
			t.Errorf("the participant's page names %v, want %v", x["watchers"], want)
		}
	}
	shown := func(is bool) func(map[string]any) bool {
		return func(m map[string]any) bool { return m["shown"] == is && m["on"] == true }
	}

	// As Guildhall starts, and as it was before: shown.
	alex, _ := l.screen(l.share, l.alex)
	coach, _ := l.screen(l.seat+"/watch", l.coach)
	coach.hears("the participant can see them", shown(true))
	alex.hears("who watches", whoIs("coach@example.com watch"))
	named("watch")

	for _, who := range []string{l.coach, l.alex} {
		if r := l.do("POST", "/api/settings/watchers", map[string]any{"shown": false}, "Cookie", who); r.status != 403 {
			t.Errorf("who is no Admin changes it: %d", r.status)
		}
	}
	l.shownTo(l.admin, false)
	alex.hears("nobody, on the page that is open", whoIs(""))
	coach.hears("the participant cannot see them", shown(false))
	named()
	if x := l.see(l.alex, learn); x["watchersShown"] != nil {
		t.Errorf("the participant's page says that it names who watches: %v", x["watchersShown"])
	}

	// A page that is opened now, and somebody who comes now: the next the page hears is that a picture is wanted.
	again, _ := l.screen(l.share, l.alex)
	again.hears("nobody is there", whoIs(""))
	admin, _ := l.screen(l.seat+"/watch", l.admin)
	admin.says(map[string]any{"next": true})
	if m := again.hears("anything", func(map[string]any) bool { return true }); !next(m) || m["who"] != nil {
		t.Errorf("the page is told that somebody came: %v", m)
	}
	named()

	// Help is always told, and only by whom.
	coach.says(map[string]any{"control": true})
	again.hears("who helps", whoIs("coach@example.com control"))
	named("control")
	coach.says(map[string]any{"control": false})
	again.hears("nobody again", whoIs(""))
	named()

	l.shownTo(l.admin, true)
	again.hears("both again", whoIs(adminEmail+" watch, coach@example.com watch"))
	named("watch", "watch")
	l.shownTo(l.admin, true) // as it is: nothing for the audit
	l.keeps("watch", "watch", "control", "control_end")
	var changes []string
	for _, x := range l.auditActions() {
		if strings.HasPrefix(x, "settings.watchers") {
			changes = append(changes, x)
		}
	}
	slices.Sort(changes)
	if !slices.Equal(changes, []string{"settings.watchers_shown_off", "settings.watchers_shown_on"}) {
		t.Errorf("the audit of the setting: %v", changes)
	}
}

// Whoever connects to the Workstation is named, whatever the setting says, and it outlives a restart.
func TestWhoConnectsIsAlwaysNamed(t *testing.T) {
	t.Parallel()
	l := newLiveSeat(t)
	l.shownTo(l.admin, false)
	l.start()
	if s := l.do("GET", "/api/settings", nil, "Cookie", l.admin).body; s["watchersShown"] != false {
		t.Fatalf("after a restart: %v", s)
	}
	learn := l.follow(strings.Replace(l.path, "teach", "learn", 1), l.alex)
	c, status := l.openDesktop(l.must(200, l.do("POST", l.seat+"/desktop", nil, "Cookie", l.coach))["path"].(string), l.coach)
	if status != 101 {
		t.Fatalf("connect: %d", status)
	}
	if _, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, Destination: "x", X224: fakevm.X224Ask}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, learn, `"does":"remote"`)
}

// An Admin's key for the settings reads and changes this one, over the API and MCP, and nothing else. It goes with the right.
func TestAKeyForTheSettings(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	boss := a.addPerson("boss@example.com", true, false)
	soc := a.organization(admin, "SOC", "olive@example.com")
	author := a.addPersonAs(admin, "teacher@example.com", false, true)
	for who, cookie := range map[string]string{"an Owner": soc.owner, "an Instructor": author} {
		if r := a.do("POST", "/api/me/keys", map[string]any{"name": "x", "days": 7, "opens": "settings"}, "Cookie", cookie); r.status != 403 {
			t.Errorf("%s makes one: %d", who, r.status)
		}
	}
	g := &agent{a: a, key: a.keyFor(boss, "settings"), version: newest}
	with := func(method, path string, body map[string]any) int {
		return a.do(method, path, body, "Authorization", "Bearer "+g.key).status
	}
	g.uses("read_settings", nil, `"watchersShown": true`)
	g.uses("show_watchers", map[string]any{"shown": "no"}, "no longer shown")
	g.uses("read_settings", nil, `"watchersShown": false`)
	if s := with("POST", "/api/settings/watchers", map[string]any{"shown": true}); s != 204 {
		t.Errorf("over the API: %d", s)
	}
	for _, x := range [][2]string{{"POST", "/api/settings"}, {"GET", "/api/people"}, {"GET", "/api/org"}, {"GET", "/api/forge"}, {"GET", "/api/audit"}, {"POST", "/api/me/keys"}} {
		if s := with(x[0], x[1], map[string]any{}); s != 403 {
			t.Errorf("it opens %v: %d", x, s)
		}
	}
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "boss@example.com")), map[string]any{"isAdmin": false}, "Cookie", admin))
	if s := with("GET", "/api/settings", nil); s != 403 {
		t.Errorf("the key of a former Admin reads: %d", s)
	}
	if s := with("POST", "/api/settings/watchers", map[string]any{"shown": false}); s != 403 {
		t.Errorf("the key of a former Admin changes: %d", s)
	}
}
