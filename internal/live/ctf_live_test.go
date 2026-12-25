package live_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
)

// TestTheStarterCTFLive takes the starter CTF through docs/first-ctf.md on a real Ludus: published and Private, it reaches
// a Trainee's Arena by an Assignment, every Check fails on the untouched desktop and passes once the files are in order,
// and the Scoreboard shows the points. It needs kali-x64-desktop-template built, and about 15 minutes:
//
//	GUILDHALL_LIVE=1 LUDUS_URL=... LUDUS_API_KEY=... scripts/test.sh run go test -count=1 ./internal/live -v -timeout 60m -run TestTheStarterCTFLive
func TestTheStarterCTFLive(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE") != "1" {
		t.Skip("live suite: set GUILDHALL_LIVE=1, LUDUS_URL, and LUDUS_API_KEY")
	}
	lc := client(t)
	before := snapshot(t, lc)
	if slices.ContainsFunc(before.users, func(u string) bool { return strings.HasPrefix(u, "guildhallp") }) || len(before.deploying) > 0 {
		t.Fatalf("use a Ludus no other Guildhall uses, with no deploy running: %+v", before)
	}
	t.Cleanup(func() { leaveNothing(t, lc, before) })
	t.Cleanup(func() { compose(t, "down", "-v") })
	composeEnv(t, nil, "up", "-d", "--wait", "--wait-timeout", "300")
	admin := login(t)

	f := upload(t, admin, courseFolder())
	f.publish(t, admin, "design", "kali-desktop", "E")
	id := f.publish(t, admin, "course", "sort-the-inbox", "")
	trainee := invite(t, admin, "trainee@guildhall.test")
	arena := func() (cs []struct{ Slug string }) {
		do(t, trainee, "GET", "/api/learn/courses?style=ctf", nil, &cs, 200)
		return cs
	}
	if got := arena(); len(got) != 0 {
		t.Fatalf("an unassigned Private CTF in the Arena: %+v", got)
	}
	do(t, admin, "POST", fmt.Sprintf("/api/courses/%d/scoreboard", id), map[string]bool{"on": true}, nil, 204)
	do(t, admin, "POST", "/api/assignments", map[string]any{"kind": "course", "slug": "sort-the-inbox",
		"personIds": []int64{personID(t, admin, "trainee@guildhall.test")}}, nil, 201)
	if got := arena(); len(got) != 1 {
		t.Fatalf("the Arena of who was given it: %+v", got)
	}

	unit := "/api/learn/courses/sort-the-inbox/units/sort-the-inbox"
	var r launched
	var made struct{ ID int64 }
	began := time.Now()
	launchUnit(t, trainee, unit, &made)
	r.id = made.ID
	wait(t, 40*time.Minute, "the desktop deployed", func() bool { return state(t, trainee, r.id) == "deployed" })
	t.Logf("deployed in %s", time.Since(began).Round(time.Second))
	states := []string{"sort-ledger", "sort-people", "keep-private", "pack"}
	at := submit(t, trainee, unit, nil)
	for _, k := range states {
		if !at.failedOnTheVM(k) {
			t.Errorf("%s did not fail on the untouched desktop: %+v", k, at)
		}
	}
	// As a learner would, with the account the page shows, and no sudo.
	vm := fmt.Sprintf("10.%d.20.15", number(t, trainee, r.id))
	said := probe(t, vm, "kali", `cd ~ && mkdir -p sorted/finance sorted/people && L=$(find /srv/inbox -name ledger.txt) &&
		cp "$L" sorted/finance/ && cp /srv/inbox/.handover sorted/people/handover.txt &&
		cp "/srv/inbox/to sort/-guest list.txt" sorted/people/guest-list.txt && chmod 700 sorted/finance &&
		tar -czf sorted.tar.gz sorted && cat sorted/finance/ledger.txt sorted/people/handover.txt sorted/people/guest-list.txt`)
	secrets := strings.Fields(said)
	if len(secrets) < 3 {
		t.Fatalf("%d secrets on the desktop", len(secrets))
	}
	secrets = secrets[len(secrets)-3:] // after anything ssh printed
	at = submit(t, trainee, unit, map[string]string{"find-ledger": secrets[0], "find-handover": secrets[1], "find-list": secrets[2]})
	if !at.Passed || at.Points != 100 || at.Total != 100 {
		t.Fatalf("the Attempt with everything in order: %+v", at)
	}
	var boards []api.Scoreboard
	do(t, trainee, "GET", "/api/learn/courses/sort-the-inbox/scoreboards", nil, &boards, 200)
	if len(boards) != 1 || len(boards[0].Entries) != 1 || boards[0].Entries[0].Points != 100 {
		t.Fatalf("the Scoreboard: %+v", boards)
	}
	destroyRange(t, lc, trainee, r)
}
