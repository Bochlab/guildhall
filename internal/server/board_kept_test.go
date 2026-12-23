package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// An Assignment whose window is edited (widened to take in alice's 30, narrowed to leave it out, or narrowed to
// leave only her earlier 10) ranks by the edit on the live board at once, and the same on the board kept when the
// version stops being the Approved one, through a retirement and through a replacement, and after a restart.
func TestAnEditedAssignmentRanksTheSameLiveAndKept(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"retire", "replace"} {
		t.Run(shape, func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			alice := a.addPerson("alice@example.com", false, false)
			aid := a.personID(admin, "alice@example.com")
			a.approvedKali(admin)
			v1 := a.privateCourse(admin, "capture", ctfCourse())
			a.setScoreboard(admin, v1, true)
			req := func(slug, opens, closes string) map[string]any {
				return map[string]any{"kind": "course", "slug": slug, "personIds": []any{aid}, "opensOn": opens, "closesOn": closes}
			}
			mk := func(slug, opens, closes string) any {
				r := a.assign(admin, req(slug, opens, closes))
				if r.status != 201 {
					t.Fatalf("assign %s: %d %v", slug, r.status, r.body)
				}
				return r.body["id"]
			}
			widened := mk("capture", dayFrom(1), "")
			narrowed := mk("capture", "", "")
			lowered := mk("capture", dayFrom(-3), "")
			a.deployUnit(alice, "guildhallp2", "capture")
			low := a.graded(alice, "capture", map[string]string{"small": "abc"})
			a.sql("UPDATE attempts SET created_at = $2 WHERE id = $1", low["id"], db.At(time.Now().Add(-48*time.Hour)))
			high := a.graded(alice, "capture", map[string]string{"small": "abc", "big": "def"})
			wantLow := fmt.Sprintf("1 alice@example.com 10 %s one#%v", a.attemptAt(alice, "capture", low["id"]), low["id"])
			wantHigh := fmt.Sprintf("1 alice@example.com 30 %s one#%v", a.attemptAt(alice, "capture", high["id"]), high["id"])
			zero := "1 alice@example.com 0 <nil>"
			for id, want := range map[any]string{widened: zero, narrowed: wantHigh, lowered: wantHigh} {
				if got := a.ranked(admin, "capture", nil, id); fmt.Sprint(got) != fmt.Sprint([]string{want}) {
					t.Fatalf("board %v before the edits: %v, want %s", id, got, want)
				}
			}
			for id, r := range map[any]map[string]any{widened: req("capture", dayFrom(-1), ""),
				narrowed: req("capture", dayFrom(1), ""), lowered: req("capture", dayFrom(-3), dayFrom(-1))} {
				if res := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), r, "Cookie", admin); res.status/100 != 2 {
					t.Fatalf("edit %v: %d %v", id, res.status, res.body)
				}
			}
			want := map[any]string{widened: wantHigh, narrowed: zero, lowered: wantLow}
			board := func(version any) map[any]string {
				got := map[any]string{}
				for id := range want {
					got[id] = fmt.Sprint(a.ranked(admin, "capture", version, id))
				}
				return got
			}
			same := func(got map[any]string) bool {
				for id, w := range want {
					if got[id] != fmt.Sprint([]string{w}) {
						return false
					}
				}
				return true
			}
			if live := board(nil); !same(live) {
				t.Fatalf("the live boards after the edits: %v, want %v", live, want)
			}
			if shape == "retire" {
				if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v1), nil, "Cookie", admin); r.status != 204 {
					t.Fatalf("retire v1: %d %v", r.status, r.body)
				}
			} else {
				f := ctfCourse()
				f["one.md"] = "Once more.\n"
				a.newVersion(admin, "capture", f)
			}
			for range 2 {
				if got := board(v1); !same(got) {
					t.Fatalf("v1's kept boards: %v, want %v", got, want)
				}
				a.start()
			}
		})
	}
}

// A kept board read while a late grade commits, wherever in the read it lands, shows alice's 10 from before or her new
// 30, never nothing; afterwards it shows the 30.
func TestAKeptBoardReadBesideAGradeKeepsAnEarnedScore(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"ListBoardArchives", "ListBoardArchiveMembers", "ListVersionScores"} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			alice := a.addPerson("alice@example.com", false, false)
			aid := a.personID(admin, "alice@example.com")
			a.approvedKali(admin)
			v1 := a.privateCourse(admin, "capture", ctfCourse())
			a.setScoreboard(admin, v1, true)
			asg := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{aid}})
			if asg.status != 201 {
				t.Fatalf("assign: %d %v", asg.status, asg.body)
			}
			a.deployUnit(alice, "guildhallp2", "capture")
			low := a.graded(alice, "capture", map[string]string{"small": "abc"})
			wantLow := fmt.Sprintf("1 alice@example.com 10 %s one#%v", a.attemptAt(alice, "capture", low["id"]), low["id"])
			a.holdGrades()
			if r := a.submitUnit(alice, "capture", "one", map[string]string{"small": "abc", "big": "def"}); r.status != 202 {
				t.Fatalf("alice's second submit: %d %v", r.status, r.body)
			}
			high := a.lastAttempt(aid)
			if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v1), nil, "Cookie", admin); r.status != 204 {
				t.Fatalf("retire v1: %d %v", r.status, r.body)
			}
			if got := a.ranked(admin, "capture", v1, asg.body["id"]); !slices.Equal(got, []string{wantLow}) {
				t.Fatalf("v1's kept board before the grade: %v", got)
			}
			reached, release := a.holdQuery(at)
			type read struct {
				boards []map[string]any
				err    error
			}
			done := make(chan read, 1)
			go func() {
				req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/learn/courses/capture/scoreboards?version=%v", a.url, v1), nil)
				req.Header.Set("Cookie", admin)
				res, err := http.DefaultClient.Do(req)
				if err != nil {
					done <- read{err: err}
					return
				}
				defer res.Body.Close()
				var r read
				r.err = json.NewDecoder(res.Body).Decode(&r.boards)
				done <- r
			}()
			<-reached
			a.releaseGrades(aid)
			release()
			r := <-done
			if r.err != nil || len(r.boards) != 1 {
				t.Fatalf("the paused read: %v %v", r.boards, r.err)
			}
			es := r.boards[0]["entries"].([]any)
			if len(es) != 1 || get(es[0], "points") != 10.0 && get(es[0], "points") != 30.0 {
				t.Fatalf("the paused read of v1's kept board: %v, want alice's 10 or 30", es)
			}
			wantHigh := fmt.Sprintf("1 alice@example.com 30 %s one#%v", a.attemptAt(alice, "capture", float64(high)), high)
			if got := a.ranked(admin, "capture", v1, asg.body["id"]); !slices.Equal(got, []string{wantHigh}) {
				t.Fatalf("v1's kept board after the grade: %v, want %s", got, wantHigh)
			}
		})
	}
}
