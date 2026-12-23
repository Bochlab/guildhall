package server_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// A create Guildhall sent earlier wins the race against the one sent after it. Ludus's refusal then names the ID and the
// number both, as for a stranger's Range under that number, so Guildhall looks which Range has its ID: its own, once.
func TestALateCreateOfOurOwnIsKnownAsOurs(t *testing.T) {
	t.Parallel()
	a := newKillable(t)
	_, trainee := a.unitReady()
	reached, release := a.holdQuery("MarkCreateAttempt")
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	<-reached
	a.kill()
	release()
	a.sql("UPDATE ranges SET create_attempted_at = $1 WHERE id = $2", db.At(time.Now().Add(-6*time.Minute)), int64(id)) // sent, no answer, long over
	var rangeID, marker string
	var number int
	if err := a.pool.QueryRowContext(context.Background(), "SELECT ludus_range_id, ludus_marker, number FROM ranges WHERE id = $1", int64(id)).Scan(&rangeID, &marker, &number); err != nil {
		t.Fatal(err)
	}
	a.ludus.LoseRaceFor(number)
	a.ludus.During(func(call string) { // the first create comes through just before the second
		if _, there := a.ludus.Ranges()[rangeID]; call == "POST /api/v2/ranges/create" && !there {
			a.ludus.AddRange(rangeID, number, "guildhallp2")
			a.ludus.SetName(rangeID, fmt.Sprintf("Guildhall Range %d %s", int(id), marker))
		}
	})
	a.restart()
	if r := a.waitState(trainee, id, "deploying"); r["number"] != float64(number) || a.calls("POST", "/api/v2/ranges/create") != 1 {
		t.Fatalf("%d creates, Range %v, want number %d", a.calls("POST", "/api/v2/ranges/create"), r, number)
	}
	rangeOf(t, a.ludus, "guildhallp2") // fails unless it is one
	a.destroyRange(trainee, id)
	a.waitGone(trainee, id)
	a.noneLeft()
}

// userUnheard has Guildhall killed while Ludus makes a person's Ludus user, which it goes on with until made, and the launch
// it was for destroyed. Guildhall then knows that user only by the name it gave it.
func (a *app) userUnheard() (admin string, person float64, made func()) {
	a.t.Helper()
	reached, made := a.ludus.HoldRequest("POST", "/api/v2/user")
	a.t.Cleanup(made)
	admin = a.adminCookie()
	kali := a.submitted(admin)["kali-desktop"]["id"]
	trainee := a.author("trainee@example.com") // to launch a design not released
	a.ludus.SetCreateDefaultRange(true)
	person = a.personID(admin, "trainee@example.com").(float64)
	id := a.launch(trainee, map[string]any{"blueprintId": kali})["id"].(float64)
	<-reached
	a.kill()
	a.restart()
	a.destroyRange(trainee, id)
	a.waitGone(trainee, id)
	if got := a.person(admin, person)["ludusUserID"]; got != "" && got != nil {
		a.t.Fatalf("Guildhall knows the Ludus user %v", got)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", person), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
		a.t.Fatalf("disable: %d %v", r.status, r.body)
	}
	return admin, person, made
}

func (a *app) removePerson(admin string, person any, action string) {
	a.t.Helper()
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/%s", person, action), nil, "Cookie", admin); r.status != 202 {
		a.t.Fatalf("%s: %d %v", action, r.status, r.body)
	}
}

func (a *app) hasPerson(admin string, person any) bool {
	return slices.ContainsFunc(a.people(admin), func(p map[string]any) bool { return p["id"] == person })
}

// A Ludus user whose create was never answered goes with its person, and so does the empty default Range Ludus made
// with it, which nobody ever had a key to. One in use stays.
func TestDeletingAPersonDeletesALudusUserGuildhallNeverHeardOf(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		action string
		used   bool
	}{{"delete", false}, {"delete-ludus-user", false}, {"delete", true}} {
		t.Run(fmt.Sprint(c.action, " used=", c.used), func(t *testing.T) {
			t.Parallel()
			a := newKillable(t)
			admin, person, made := a.userUnheard()
			made()
			eventually(t, "the Ludus user made, with a default Range", func() bool {
				_, there := a.ludus.User("guildhallp2")
				return there && a.ludus.Ranges()["guildhallp2"].RangeID != ""
			})
			if c.used {
				a.ludus.FinishDeploy("guildhallp2", "SUCCESS")
			}
			if a.person(admin, person)["ludusUserUnsure"] != true { // the page offers the removal by it
				t.Fatalf("the People page: %v", a.person(admin, person))
			}
			a.removePerson(admin, person, c.action)
			eventually(t, "the Ludus user is gone", func() bool { _, there := a.ludus.User("guildhallp2"); return !there })
			if c.action == "delete" {
				eventually(t, "the person is gone", func() bool { return !a.hasPerson(admin, person) })
			}
			if _, there := a.ludus.Ranges()["guildhallp2"]; there != c.used {
				t.Fatalf("the default Range is there: %v, want %v", there, c.used)
			}
			eventually(t, "the audit of it", func() bool { return slices.Contains(a.auditActions(), "ludus.delete_user") })
		})
	}
}

// The person stays until Ludus can no longer be making their user, and is removed then.
func TestDeletingAPersonWaitsForALudusUserStillBeingMade(t *testing.T) {
	t.Parallel()
	for _, made := range []bool{true, false} {
		t.Run(fmt.Sprint("made=", made), func(t *testing.T) {
			t.Parallel()
			a := newKillable(t)
			admin, person, release := a.userUnheard()
			a.removePerson(admin, person, "delete")
			a.goesOn()
			if !a.hasPerson(admin, person) {
				t.Fatal("the person went while Ludus may still make their user")
			}
			if made {
				release()
			} else {
				a.sql("UPDATE people SET ludus_user_attempted_at = $1 WHERE id = $2", db.At(time.Now().Add(-6*time.Minute)), int64(person))
			}
			eventually(t, "the person is gone", func() bool { return !a.hasPerson(admin, person) })
			if _, there := a.ludus.User("guildhallp2"); there {
				t.Fatal("their Ludus user is left behind")
			}
		})
	}
}

// Guildhall killed while Ludus makes a person's Ludus user asks for no second one: it waits for the first, and the launch
// goes on with it. Two at once in Ludus can end with the one's clean-up removing the other's user and pool.
func TestALudusUserStillBeingMadeIsWaitedFor(t *testing.T) {
	t.Parallel()
	a := newKillable(t)
	admin := a.adminCookie()
	kali := a.submitted(admin)["kali-desktop"]["id"]
	trainee := a.author("trainee@example.com")
	reached, made := a.ludus.HoldRequest("POST", "/api/v2/user")
	defer made()
	id := a.launch(trainee, map[string]any{"blueprintId": kali})["id"].(float64)
	<-reached
	before := len(a.ludus.Calls())
	a.kill()
	a.restart()
	a.goesOn()
	for _, c := range a.ludus.Calls()[before:] {
		if c.Method == "POST" && c.Path == "/api/v2/user" {
			t.Fatal("a second create was sent while the first runs")
		}
	}
	for _, j := range a.jobs("range") {
		if j.Attempts > 0 || j.Error != "" {
			t.Fatalf("the wait used up a try: %v", j)
		}
	}
	made()
	a.waitState(trainee, id, "deploying")
	if _, second := a.ludus.User("guildhallp2v2"); second || a.person(admin, a.personID(admin, "trainee@example.com"))["ludusUserID"] != "guildhallp2" {
		t.Fatal("not one Ludus user, the first")
	}
}
