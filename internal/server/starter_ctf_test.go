package server_test

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The starter CTF, approved, is Private: who has no Assignment of it reads nothing. An Assignment puts it in the Arena of
// its people and gives them a Scoreboard; Public puts it in everybody's, without a place on that board.
func TestTheStarterCTFReachesItsPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice, bob := a.addPerson("alice@example.com", false, false), a.addPerson("bob@example.com", false, false)
	a.approvedKali(admin)
	r := a.must(200, a.submitCourse(admin, "sort-the-inbox"))
	a.must(200, a.approve(admin, r["id"], ""))
	id := a.courseVersions(admin, "sort-the-inbox")[0]["id"]

	arena := func(who string) (out []string) {
		_, list := a.list(who, "/api/learn/courses?style=ctf")
		for _, c := range list {
			out = append(out, fmt.Sprint(c["slug"]))
		}
		return out
	}
	boards := func(who string) int {
		_, list := a.list(who, "/api/learn/courses/sort-the-inbox/scoreboards")
		return len(list)
	}
	for _, who := range []string{alice, bob} {
		if got := arena(who); len(got) != 0 || a.learn(who, "sort-the-inbox").status != 404 {
			t.Fatalf("a Private CTF nobody was given: %v", got)
		}
	}

	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "sort-the-inbox", "personIds": []any{a.personID(admin, "alice@example.com")}}))
	if r := a.setScoreboard(admin, id, true); r.status != 204 {
		t.Fatalf("the Scoreboard: %d %v", r.status, r.body)
	}
	if got := arena(alice); fmt.Sprint(got) != "[sort-the-inbox]" || boards(alice) != 1 {
		t.Fatalf("Alice, who was given it: %v with %d boards", got, boards(alice))
	}
	if got := arena(bob); len(got) != 0 || a.learn(bob, "sort-the-inbox").status != 404 {
		t.Fatalf("Bob, who was not: %v", got)
	}

	if r := a.setVisibility(admin, id, true); r.status != 204 {
		t.Fatalf("Public: %d %v", r.status, r.body)
	}
	if got := arena(bob); fmt.Sprint(got) != "[sort-the-inbox]" || boards(bob) != 0 {
		t.Fatalf("Bob, once it is Public: %v with %d boards", got, boards(bob))
	}
}

// Each command of the starter CTF fails on an untouched desktop, and passes once the hints were followed. Its folders lie
// in a temporary one here, and no command needs sudo.
func TestTheStarterCTFsChecksHoldInAShell(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../starter/courses/sort-the-inbox/course.yml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Units []struct {
			PassMark float64 `yaml:"pass_mark"`
			Checks   []struct {
				Key, Kind, Path, Command string
				Points                   int
			}
		}
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	here := strings.NewReplacer("sudo ", "", "/srv/inbox", root+"/inbox", "/home/kali", root+"/kali", "-user kali", "-user "+me.Uid)
	sh := func(command string) error { return exec.Command("sh", "-c", here.Replace(command)).Run() }
	points, commands := 0, map[string]string{}
	for _, k := range c.Units[0].Checks {
		points += k.Points
		switch k.Kind {
		case "seeded_flag":
			at := here.Replace(k.Path)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte("secret of "+k.Key+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		case "state":
			commands[k.Key] = k.Command
		}
	}
	if points != 100 || len(commands) != 4 {
		t.Fatalf("%d points and %d commands", points, len(commands))
	}
	held := func(want string) {
		t.Helper()
		var got []string
		for _, key := range []string{"sort-ledger", "sort-people", "keep-private", "pack"} {
			if sh(commands[key]) == nil {
				got = append(got, key)
			}
		}
		if s := strings.Join(got, " "); s != want {
			t.Fatalf("what passes is %q, want %q", s, want)
		}
	}
	do := func(command string) {
		t.Helper()
		if err := sh(command); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}
	held("")
	do("mkdir -p /home/kali/sorted/finance /home/kali/sorted/people && chmod 755 /home/kali/sorted/finance")
	held("")
	do("cp /srv/inbox/incoming/2024/spring/ledger.txt /home/kali/sorted/finance")
	held("sort-ledger")
	do("cp /srv/inbox/.handover /home/kali/sorted/people/handover.txt")
	do("cd /home/kali && tar -czf sorted.tar.gz sorted") // one file short
	held("sort-ledger")
	do(`cp "/srv/inbox/to sort/-guest list.txt" /home/kali/sorted/people/guest-list.txt`)
	held("sort-ledger sort-people")
	do("chmod 700 /home/kali/sorted/finance")
	held("sort-ledger sort-people keep-private")
	do("cd /home/kali && tar -czf sorted.tar.gz ./sorted")
	held("sort-ledger sort-people keep-private pack")
}
