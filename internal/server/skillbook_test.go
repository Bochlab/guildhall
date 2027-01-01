package server_test

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// book is the Skillbook of a Work Role as cookie reads it.
func (a *app) book(cookie string, role any) map[string]any {
	a.t.Helper()
	return a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v/skillbook", role), nil, "Cookie", cookie))
}

// showing is the version a page with the Skillbook shows: the one being prepared, else the one in use.
func showing(book map[string]any) map[string]any {
	for _, k := range []string{"preparing", "published"} {
		if v, ok := book[k].(map[string]any); ok {
			return v
		}
	}
	return map[string]any{"id": 0, "revision": 0, "lines": []any{}}
}

func lineOf(version map[string]any, id any) map[string]any {
	for _, l := range sliceOf(version["lines"]) {
		if l := l.(map[string]any); l["id"] == id {
			return l
		}
	}
	return map[string]any{}
}

// suggest sends changes on top of the version on, as a page that shows it does.
func (a *app) suggest(cookie string, role any, on map[string]any, changes ...map[string]any) resp {
	a.t.Helper()
	list := []any{}
	for _, c := range changes {
		c := maps.Clone(c)
		if l := lineOf(on, c["id"]); l["id"] != nil {
			for _, k := range []string{"revision", "section", "text", "scenarioId"} {
				if _, ok := c[k]; !ok && l[k] != nil {
					c[k] = l[k]
				}
			}
		}
		if _, ok := c["reason"]; !ok {
			c["reason"] = "It reads better."
		}
		list = append(list, c)
	}
	return a.do("POST", fmt.Sprintf("/api/work-roles/%v/skillbook/changes", role), map[string]any{"versionId": on["id"], "revision": on["revision"], "changes": list}, "Cookie", cookie)
}

// judge sends, returns, publishes or drops the version on.
func (a *app) judge(cookie string, role any, decision string, on map[string]any, reason string) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/work-roles/%v/skillbook/%s", role, decision), map[string]any{"versionId": on["id"], "revision": on["revision"], "reason": reason}, "Cookie", cookie)
}

// publish has by suggest changes, and approver approve them.
func (a *app) publish(by, approver string, role any, changes ...map[string]any) {
	a.t.Helper()
	a.must(204, a.suggest(by, role, showing(a.book(by, role)), changes...))
	a.must(204, a.judge(by, role, "send", showing(a.book(by, role)), ""))
	a.must(204, a.judge(approver, role, "publish", showing(a.book(approver, role)), ""))
}

// items are n new line items.
func items(n int, section string) []map[string]any {
	var out []map[string]any
	for i := range n {
		out = append(out, map[string]any{"section": section, "text": fmt.Sprintf("Show %s %d", section, i+1)})
	}
	return out
}

func (a *app) way(cookie string, role, person any) map[string]any {
	a.t.Helper()
	return a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v/people/%v/way", role, person), nil, "Cookie", cookie))
}

func (a *app) myWay(cookie string, role any) map[string]any {
	a.t.Helper()
	return a.must(200, a.do("GET", fmt.Sprintf("/api/learn/roles/%v", role), nil, "Cookie", cookie))
}

// standing is how far somebody is: the state of their Skillbook, what is signed and of how many.
func standingOf(way map[string]any) string {
	s := way["standing"].(map[string]any)
	return fmt.Sprintf("%v %v/%v v%v", s["skillbook"], s["signed"], s["items"], s["version"])
}

// theirs are the line items of a way from number from to to, as a page that shows it sends them.
func theirs(way map[string]any, from, to int) []any {
	out := []any{}
	for _, x := range sliceOf(way["items"])[from-1 : to] {
		x := x.(map[string]any)
		out = append(out, map[string]any{"id": x["id"], "meaning": x["meaning"]})
	}
	return out
}

func (a *app) sign(cookie string, role, person any, way map[string]any, items []any, with map[string]any) resp {
	a.t.Helper()
	body := map[string]any{"versionId": way["versionId"], "items": items}
	maps.Copy(body, with)
	return a.do("POST", fmt.Sprintf("/api/work-roles/%v/people/%v/signatures", role, person), body, "Cookie", cookie)
}

func (a *app) decideNow(cookie string, role, person any, decision, reason string) resp {
	a.t.Helper()
	return a.decide(cookie, role, person, decision, a.way(cookie, role, person)["revision"], reason)
}

// onward has the person ask for their Skillbook or submit it, from their page as it is now.
func (a *app) onward(cookie string, role any, step string) resp {
	a.t.Helper()
	w := a.myWay(cookie, role)
	return a.do("POST", fmt.Sprintf("/api/learn/roles/%v/%s", role, step), map[string]any{"revision": w["revision"], "versionId": w["versionId"]}, "Cookie", cookie)
}

// openBook has learner ask for the Skillbook and by open it.
func (a *app) openBook(by, learner string, role, person any) {
	a.t.Helper()
	a.must(204, a.onward(learner, role, "ask-skillbook"))
	a.must(204, a.decideNow(by, role, person, "open-skillbook", ""))
}

// into puts a new member of the team in a Work Role.
func (o *team) into(role any, email string) (id any, cookie string) {
	o.t.Helper()
	id, cookie = o.member(email)
	if _, got := o.several(o.owner, o.at("/people"), map[string]any{"do": "assign", "targetId": role, "people": chosen(id)}); got[0]["done"] != true {
		o.t.Fatal(got)
	}
	return id, cookie
}

// A new version keeps each signature whose meaning is the same, and asks only for what is new or means something else. Who
// submitted is certified on what they submitted, and who is certified stays so.
func TestANewVersionKeepsWhatWasSigned(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	o := a.organization(a.adminCookie(), "SOC", "ann@example.com")
	role := o.role("Analyst")
	_, tom := o.trainer("tom@example.com", role)
	_, tia := o.trainer("tia@example.com", role)
	half, halfC := o.into(role, "half@example.com")
	sent, sentC := o.into(role, "sent@example.com")
	done, doneC := o.into(role, "done@example.com")

	// The first version needs no reasons.
	all := items(100, "Basics")
	for i := range all {
		all[i]["reason"] = ""
	}
	a.publish(tom, tia, role, all...)
	for _, p := range []struct {
		id     any
		cookie string
		signed int
	}{{half, halfC, 80}, {sent, sentC, 100}, {done, doneC, 100}} {
		a.openBook(tom, p.cookie, role, p.id)
		w := a.way(tom, role, p.id)
		if r := a.must(200, a.sign(tom, role, p.id, w, theirs(w, 1, p.signed), nil)); r["signed"] != float64(p.signed) {
			t.Fatal(r)
		}
	}
	if r := a.onward(halfC, role, "submit"); r.status != 409 {
		t.Fatalf("submitted with 20 unsigned: %d %v", r.status, r.body)
	}
	for _, c := range []string{sentC, doneC} {
		a.must(204, a.onward(c, role, "submit"))
	}
	a.must(204, a.decideNow(o.owner, role, done, "certify", ""))
	certified := a.way(o.owner, role, done)["standing"]

	// Reword 1, change what 2 asks for, remove 3, add five.
	now := showing(a.book(tia, role))
	line := func(n int) any { return sliceOf(now["lines"])[n-1].(map[string]any)["id"] }
	changes := append([]map[string]any{{"id": line(1), "text": "Show the first thing"}, {"id": line(2), "text": "Show it on two machines", "asks": true}, {"id": line(3), "removed": true}}, items(5, "More")...)
	a.must(204, a.suggest(tia, role, now, changes...))
	next := a.book(tia, role)["preparing"].(map[string]any)
	if got := fmt.Sprint(next["impact"]); got != "map[certified:1 partway:1 signatures:6 submitted:1]" {
		t.Errorf("what publishing it means: %s", got)
	}
	for n, want := range map[int]string{1: "words", 2: "asks", 3: "removed"} {
		if l := lineOf(next, line(n)); l["change"] != want || l["reason"] != "It reads better." || l["byEmail"] != "tia@example.com" {
			t.Errorf("line %d: %v", n, l)
		}
	}
	before := a.way(tom, role, half) // a page opened before the new version
	a.must(204, a.judge(tia, role, "send", next, ""))
	a.must(204, a.judge(tom, role, "publish", showing(a.book(tom, role)), ""))

	if got := standingOf(a.way(tom, role, half)); got != "open 78/104 v2" { // 26 to go
		t.Errorf("who was partway: %s", got)
	}
	if got := standingOf(a.way(tom, role, sent)); got != "submitted 100/100 v1" {
		t.Errorf("who submitted: %s", got)
	}
	if got := a.way(o.owner, role, done)["standing"]; fmt.Sprint(got) != fmt.Sprint(certified) {
		t.Errorf("who is certified: %v, was %v", got, certified)
	}
	if r := a.sign(tom, role, half, before, theirs(before, 90, 90), nil); r.status != 409 {
		t.Errorf("signed on the old version: %d", r.status)
	}
	fresh := a.way(tom, role, half)
	if r := a.sign(tom, role, half, fresh, []any{map[string]any{"id": line(2), "meaning": 1}}, nil); r.status != 409 {
		t.Errorf("signed for what the line asked before: %d", r.status)
	}
	// What was signed for the other meaning shows, and counts no more.
	for _, x := range sliceOf(a.myWay(halfC, role)["items"]) {
		if x := x.(map[string]any); x["id"] == line(2) && (x["signature"] != nil || len(sliceOf(x["before"])) != 1) {
			t.Errorf("the line that asks for something else: %v", x)
		}
	}
	a.must(204, a.decideNow(o.owner, role, sent, "certify", ""))
	if got := standingOf(a.way(tom, role, sent)); got != "certified 100/100 v1" {
		t.Errorf("certified on what they submitted: %s", got)
	}
	// The old version can be read, by somebody in the role too, who is not told who suggested what.
	old := a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v/skillbook/1", role), nil, "Cookie", halfC))
	if len(sliceOf(old["lines"])) != 100 {
		t.Errorf("the old version: %v", old)
	}
	if v2 := fmt.Sprint(a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v/skillbook/2", role), nil, "Cookie", halfC))); strings.Contains(v2, "@example.com") || strings.Contains(v2, "reads better") {
		t.Errorf("the new version names who suggested it: %s", v2)
	}
	// A certification is never taken back: nothing a person can ask for does it.
	for _, d := range []string{"return", "decline-skillbook", "open-skillbook", "certify"} {
		if r := a.decideNow(o.owner, role, done, d, "No."); r.status < 400 {
			t.Errorf("%s after certified: %d", d, r.status)
		}
	}
	id := sliceOf(a.way(tom, role, done)["items"])[0].(map[string]any)["signature"].(map[string]any)["id"]
	if r := a.do("POST", fmt.Sprintf("/api/work-roles/%v/people/%v/signatures/%v/withdraw", role, done, id), map[string]any{"reason": "No."}, "Cookie", tom); r.status != 409 {
		t.Errorf("withdrew what somebody was certified on: %d", r.status)
	}
	a.must(204, a.decideNow(o.owner, role, done, "end", "They left the shift."))
	if _, got := a.several(o.owner, o.at("/people"), map[string]any{"do": "assign", "targetId": role, "people": chosen(done)}); got[0]["done"] != true {
		t.Fatal(got)
	}
	if got := a.way(o.owner, role, done)["standing"]; fmt.Sprint(got) != fmt.Sprint(certified) {
		t.Errorf("certified after leaving and coming back: %v", got)
	}
}

// Two trainers change a Skillbook, and neither approves it: a third does. An old page decides nothing.
func TestSomebodyElseApprovesASkillbook(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	o := a.organization(admin, "SOC", "ann@example.com")
	role := o.role("Analyst")
	_, tom := o.trainer("tom@example.com", role)
	_, tia := o.trainer("tia@example.com", role)
	_, tim := o.trainer("tim@example.com", role)
	_, learner := o.into(role, "sam@example.com")

	// The only Owner writes the first version and may approve it, as it is theirs alone to answer for.
	a.must(204, a.suggest(o.owner, role, showing(a.book(o.owner, role)), items(4, "Basics")...))
	first := showing(a.book(o.owner, role))
	if r := a.judge(o.owner, role, "publish", first, ""); r.status != 409 {
		t.Errorf("published before it was sent: %d", r.status)
	}
	a.must(204, a.judge(o.owner, role, "send", first, ""))
	a.must(204, a.judge(o.owner, role, "publish", showing(a.book(o.owner, role)), ""))

	page := showing(a.book(tom, role))
	line := func(n int) any { return sliceOf(page["lines"])[n-1].(map[string]any)["id"] }
	if r := a.suggest(tom, role, page, map[string]any{"id": line(1), "text": "Better", "reason": " "}); r.status != 400 {
		t.Errorf("a change without a reason: %d", r.status)
	}
	a.must(204, a.suggest(tom, role, page, map[string]any{"id": line(1), "text": "Better"}))
	// Tia has the page from before: what nobody touched she can change, what Tom changed she cannot.
	a.must(204, a.suggest(tia, role, page, map[string]any{"id": line(2), "text": "Something else", "asks": true}))
	if r := a.suggest(tia, role, page, map[string]any{"id": line(1), "text": "Mine"}); r.status != 409 {
		t.Errorf("wrote over a change she had not seen: %d", r.status)
	}
	a.must(204, a.suggest(tia, role, page, map[string]any{"section": "Basics", "text": "Fifth", "before": line(3)}))
	next := showing(a.book(tia, role))
	if got := textsOf(next); got != "Better|Something else|Fifth|Show Basics 3|Show Basics 4" {
		t.Errorf("the order: %s", got)
	}
	if got := len(sliceOf(next["editors"])); got != 2 {
		t.Errorf("who changed it: %v", next["editors"])
	}
	a.must(204, a.judge(tia, role, "send", next, ""))
	sent := showing(a.book(tim, role))
	for name, c := range map[string]string{"Tom": tom, "Tia": tia} {
		if r := a.judge(c, role, "publish", sent, ""); r.status != 403 {
			t.Errorf("%s approves what they changed: %d %v", name, r.status, r.body)
		}
		if v := showing(a.book(c, role)); v["approve"] == true || v["why"] == nil {
			t.Errorf("%s is offered to approve it: %v", name, v)
		}
		if w := fmt.Sprint(a.must(200, a.do("GET", "/api/org", nil, "Cookie", c))["waiting"]); strings.Contains(w, "version") {
			t.Errorf("it waits for %s: %s", name, w)
		}
	}
	if w := fmt.Sprint(a.must(200, a.do("GET", "/api/org", nil, "Cookie", tim))["waiting"]); !strings.Contains(w, "kind:version") || !strings.Contains(w, "tia@example.com") {
		t.Errorf("it does not wait for Tim: %s", w)
	}
	if r := a.judge(learner, role, "publish", sent, ""); r.status != 403 {
		t.Errorf("somebody in the role approves it: %d", r.status)
	}
	if v := a.book(learner, role); v["preparing"] != nil || textsOf(showing(v)) != "Show Basics 1|Show Basics 2|Show Basics 3|Show Basics 4" {
		t.Errorf("somebody in the role reads what is being prepared: %v", v)
	}
	// Sent back with a reason, changed while it is under review: each is another page.
	if r := a.judge(tim, role, "return", sent, ""); r.status != 400 {
		t.Errorf("sent back without a reason: %d", r.status)
	}
	a.must(204, a.judge(tim, role, "return", sent, "Say on which machine."))
	if v := showing(a.book(tom, role)); v["state"] != "draft" || v["returned"] != "Say on which machine." {
		t.Errorf("sent back: %v", v)
	}
	a.must(204, a.judge(tom, role, "send", showing(a.book(tom, role)), ""))
	sent = showing(a.book(tim, role))
	a.must(204, a.suggest(tom, role, sent, map[string]any{"id": line(4), "text": "On the second machine"}))
	if r := a.judge(tim, role, "publish", sent, ""); r.status != 409 {
		t.Errorf("published what changed since the page was read: %d", r.status)
	}
	a.must(204, a.judge(tim, role, "publish", showing(a.book(tim, role)), ""))
	if b := a.book(tom, role); b["preparing"] != nil || b["published"].(map[string]any)["number"] != 2.0 || len(sliceOf(b["versions"])) != 2 {
		t.Errorf("after it was approved: %v", b)
	}

	// Undo puts a line back as it was and where it was, and what was only suggested goes.
	page = showing(a.book(tom, role))
	a.must(204, a.suggest(tom, role, page, map[string]any{"id": line(2), "before": 0}, map[string]any{"id": line(3), "removed": true}, map[string]any{"section": "Basics", "text": "Sixth"}))
	next = showing(a.book(tom, role))
	if got := textsOf(next); got != "Better|(Fifth)|Show Basics 3|On the second machine|Something else|Sixth" || next["changes"] != 3.0 {
		t.Errorf("before it is undone: %s, %v changes", got, next["changes"])
	}
	a.must(204, a.suggest(tia, role, next, map[string]any{"id": line(3), "undo": true}, map[string]any{"id": line(2), "undo": true}, map[string]any{"id": sliceOf(next["lines"])[5].(map[string]any)["id"], "undo": true}))
	if v := showing(a.book(tom, role)); textsOf(v) != textsOf(page) || v["changes"] != nil {
		t.Errorf("undone: %s, %v changes", textsOf(v), v["changes"])
	}
	if r := a.judge(tia, role, "send", showing(a.book(tia, role)), ""); r.status != 400 {
		t.Errorf("sent without a change: %d", r.status)
	}
	// Two people changed it, so a trainer does not throw it away.
	if r := a.judge(tia, role, "drop", showing(a.book(tia, role)), ""); r.status != 403 {
		t.Errorf("a trainer dropped what another suggested: %d", r.status)
	}
	a.must(204, a.judge(o.owner, role, "drop", showing(a.book(o.owner, role)), ""))

	// With a second Owner, the first approves their own no more.
	o.must(204, o.do("POST", fmt.Sprintf("/api/organizations/%v/owners", o.id), map[string]any{"personId": o.personID(admin, "tim@example.com"), "owner": true}, "Cookie", admin))
	a.must(204, a.suggest(o.owner, role, showing(a.book(o.owner, role)), items(1, "Extra")...))
	a.must(204, a.judge(o.owner, role, "send", showing(a.book(o.owner, role)), ""))
	if r := a.judge(o.owner, role, "publish", showing(a.book(o.owner, role)), ""); r.status != 403 {
		t.Errorf("one of two Owners approves their own: %d", r.status)
	}
	// Nor does an Admin who changed it and owns nothing.
	a.must(204, a.suggest(admin, role, showing(a.book(admin, role)), items(1, "Admin")...))
	if r := a.judge(admin, role, "publish", showing(a.book(admin, role)), ""); r.status != 403 {
		t.Errorf("an Admin approves their own: %d", r.status)
	}
}

// textsOf are the line items of a version in order, those it removes in brackets.
func textsOf(version map[string]any) string {
	var out []string
	for _, l := range sliceOf(version["lines"]) {
		l := l.(map[string]any)
		if l["change"] == "removed" {
			out = append(out, fmt.Sprintf("(%v)", l["text"]))
		} else {
			out = append(out, fmt.Sprint(l["text"]))
		}
	}
	return strings.Join(out, "|")
}

// Nobody signs for, opens, records or certifies themself; only a trainer signs and only an Owner certifies. A right taken
// away ends with the next request, whatever page is open.
func TestNobodySignsOrCertifiesThemself(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	o := a.organization(admin, "SOC", "ann@example.com")
	other := a.organization(admin, "Networks", "bob@example.com")
	role, second := o.role("Analyst"), o.role("Lead")
	tomID, tom := o.trainer("tom@example.com", role)
	_, lee := o.trainer("lee@example.com", second)
	sam, samC := o.into(role, "sam@example.com")
	ann := a.personID(admin, "ann@example.com")
	a.publish(tom, o.owner, role, items(3, "Basics")...)
	for _, id := range []any{tomID, ann} {
		by := o.owner
		if id == ann {
			by = admin
		}
		if _, got := a.several(by, o.at("/people"), map[string]any{"do": "assign", "targetId": role, "people": chosen(id)}); got[0]["done"] != true {
			t.Fatal(got)
		}
	}
	a.openBook(tom, samC, role, sam)

	// A trainer in the role they train, and an Owner.
	a.must(204, a.onward(tom, role, "ask-skillbook"))
	if r := a.decideNow(tom, role, tomID, "open-skillbook", ""); r.status != 403 {
		t.Errorf("a trainer opens their own Skillbook: %d", r.status)
	}
	if r := a.decideNow(tom, role, tomID, "qualify", "I know it."); r.status != 403 {
		t.Errorf("a trainer records themself as Qualified: %d", r.status)
	}
	a.must(204, a.decideNow(o.owner, role, tomID, "open-skillbook", ""))
	own := a.way(tom, role, tomID)
	if own["signs"] == true {
		t.Error("a trainer is offered to sign their own")
	}
	if r := a.sign(tom, role, tomID, own, theirs(own, 1, 3), nil); r.status != 403 {
		t.Errorf("a trainer signs their own: %d", r.status)
	}
	w := a.way(tom, role, sam)
	for name, c := range map[string]string{"an Owner who is no trainer": o.owner, "an Admin": admin, "the learner": samC} {
		if r := a.sign(c, role, sam, w, theirs(w, 1, 1), nil); r.status != 403 {
			t.Errorf("%s signs: %d %v", name, r.status, r.body)
		}
	}
	for name, c := range map[string]string{"a trainer of another role": lee, "another Organization's Owner": other.owner} {
		if r := a.sign(c, role, sam, w, theirs(w, 1, 1), nil); r.status != 404 {
			t.Errorf("%s signs: %d %v", name, r.status, r.body)
		}
		for _, path := range []string{"/people/%v/way", "/skillbook"} {
			if strings.Contains(path, "%v") {
				path = fmt.Sprintf(path, sam)
			} else if c == lee {
				continue // belongs to the Organization
			}
			if r := a.do("GET", fmt.Sprintf("/api/work-roles/%v%s", role, path), nil, "Cookie", c); r.status != 404 {
				t.Errorf("%s reads %s: %d", name, path, r.status)
			}
		}
	}
	if s := fmt.Sprint(a.book(lee, role)); strings.Contains(s, "tom@example.com") {
		t.Errorf("who approved shows to whoever does not decide: %s", s)
	}
	a.must(200, a.sign(tom, role, sam, w, theirs(w, 1, 2), map[string]any{"note": "On the second try."}))
	// Tom is unticked with the page open: what he signed counts on, and he signs nothing more.
	a.must(204, a.tick(o.owner, role, tomID, false))
	if r := a.sign(tom, role, sam, w, theirs(w, 3, 3), nil); r.status < 400 {
		t.Errorf("signed after the right was taken away: %d", r.status)
	}
	if got := standingOf(a.myWay(samC, role)); got != "open 2/3 v1" {
		t.Errorf("what Tom signed: %s", got)
	}
	a.must(204, a.tick(o.owner, role, tomID, true))
	a.must(200, a.sign(tom, role, sam, w, theirs(w, 3, 3), nil))
	// A page of before shows no version of its own to submit on.
	mine := a.myWay(samC, role)
	if r := a.do("POST", fmt.Sprintf("/api/learn/roles/%v/submit", role), map[string]any{"revision": mine["revision"], "versionId": 0}, "Cookie", samC); r.status != 409 {
		t.Errorf("submitted without the version: %d", r.status)
	}
	a.must(204, a.onward(samC, role, "submit"))
	for name, c := range map[string]string{"a trainer": tom, "an Admin who owns nothing": admin} {
		if r := a.decideNow(c, role, sam, "certify", ""); r.status != 403 {
			t.Errorf("%s certifies: %d %v", name, r.status, r.body)
		}
	}
	if r := a.decideNow(o.owner, role, ann, "certify", ""); r.status != 403 {
		t.Errorf("an Owner certifies themself: %d", r.status)
	}
	// A signature is taken back with a reason, and the Owner's page from before certifies nothing.
	page := a.way(o.owner, role, sam)
	given := sliceOf(page["items"])[0].(map[string]any)["signature"].(map[string]any)
	back := fmt.Sprintf("/api/work-roles/%v/people/%v/signatures/%v/withdraw", role, sam, given["id"])
	if r := a.do("POST", back, map[string]any{"reason": ""}, "Cookie", tom); r.status != 400 {
		t.Errorf("withdrawn without a reason: %d", r.status)
	}
	if r := a.do("POST", back, map[string]any{"reason": "Wrong person."}, "Cookie", o.owner); r.status != 403 {
		t.Errorf("withdrawn by an Owner who is no trainer: %d", r.status)
	}
	a.must(204, a.do("POST", back, map[string]any{"reason": "Wrong person."}, "Cookie", tom))
	if a.way(o.owner, role, sam)["revision"] == page["revision"] {
		t.Error("the Owner's page is not told that a signature was withdrawn")
	}
	if r := a.decide(o.owner, role, sam, "certify", page["revision"], ""); r.status != 409 {
		t.Errorf("certified on a page from before: %d", r.status)
	}
	if r := a.decideNow(o.owner, role, sam, "certify", ""); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "not every line item") {
		t.Errorf("certified with one unsigned: %d %v", r.status, r.body)
	}
	if b := sliceOf(a.myWay(samC, role)["items"])[0].(map[string]any)["before"]; !strings.Contains(fmt.Sprint(b), "Wrong person.") {
		t.Errorf("the withdrawn signature is gone: %v", b)
	}
	w = a.way(tom, role, sam)
	a.must(200, a.sign(tom, role, sam, w, theirs(w, 1, 1), nil))
	// With all signed again, only the age of the Owner's page is in the way.
	if r := a.decide(o.owner, role, sam, "certify", page["revision"], ""); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "changed meanwhile") {
		t.Errorf("certified on a page from before the last signature: %d %v", r.status, r.body)
	}
	// An Owner who is one no more certifies nothing.
	page = a.way(o.owner, role, sam)
	own2 := fmt.Sprintf("/api/organizations/%v/owners", o.id)
	a.must(204, a.do("POST", own2, map[string]any{"personId": ann, "owner": false}, "Cookie", admin))
	if r := a.decide(o.owner, role, sam, "certify", page["revision"], ""); r.status < 400 {
		t.Errorf("certified after the right was taken away: %d", r.status)
	}
	a.must(204, a.do("POST", own2, map[string]any{"personId": ann, "owner": true}, "Cookie", admin))
	a.must(204, a.decideNow(o.owner, role, sam, "return", "Show the last one again."))
	if w := a.myWay(samC, role); standingOf(w) != "open 3/3 v1" || w["returned"].(map[string]any)["reason"] != "Show the last one again." || w["submit"] != true {
		t.Errorf("sent back: %v", w)
	}
	a.must(204, a.onward(samC, role, "submit"))
	a.must(204, a.decideNow(o.owner, role, sam, "certify", "Well done."))
	if got := standingOf(a.myWay(samC, role)); got != "certified 3/3 v1" {
		t.Error(got)
	}
	// The history names each step, and the audit log too.
	var kinds []string
	for _, e := range sliceOf(a.myWay(samC, role)["history"]) {
		kinds = append(kinds, fmt.Sprint(e.(map[string]any)["kind"]))
	}
	if got := strings.Join(kinds, " "); got != "certified submitted returned submitted book_opened book_requested assigned" {
		t.Errorf("the history: %s", got)
	}
	for _, x := range []string{"skillbook.sign", "skillbook.withdraw_signature", "role.certify", "role.return", "skillbook.publish"} {
		if a.count("SELECT count(*) FROM audit_events WHERE action = $1", x) == 0 {
			t.Errorf("no audit line %s", x)
		}
	}
}

// At the same moment only one of two requests counts, and never on an old page.
func TestTwoAtOnceOnASkillbook(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	o := a.organization(admin, "SOC", "ann@example.com")
	role := o.role("Analyst")
	_, tom := o.trainer("tom@example.com", role)
	_, tia := o.trainer("tia@example.com", role)
	benID, ben := o.member("ben@example.com")
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", o.id), map[string]any{"personId": benID, "owner": true}, "Cookie", admin))
	sam, samC := o.into(role, "sam@example.com")
	a.publish(tom, tia, role, items(10, "Basics")...)
	a.openBook(tom, samC, role, sam)
	// together sends the same moment, and gives how each was answered.
	together := func(calls ...func() resp) []int {
		out := make([]int, len(calls))
		var wg sync.WaitGroup
		go_ := make(chan struct{})
		for i, call := range calls {
			wg.Go(func() { <-go_; out[i] = call().status })
		}
		close(go_)
		wg.Wait()
		slices.Sort(out)
		return out
	}
	// Both trainers sign all ten: each is signed once.
	w := a.way(tom, role, sam)
	sign := func(c string) func() resp {
		return func() resp { return a.sign(c, role, sam, w, theirs(w, 1, 10), nil) }
	}
	if got := together(sign(tom), sign(tia)); got[0] != 200 || got[1] != 200 {
		t.Errorf("both sign: %v", got)
	}
	if n := a.count("SELECT count(*) FROM skillbook_signatures"); n != 10 {
		t.Errorf("%d signatures of 10 line items", n)
	}
	// Sam submits while a new version is published: on one of them, whole, and never in between.
	a.must(204, a.suggest(tom, role, showing(a.book(tom, role)), items(2, "New")...))
	a.must(204, a.judge(tom, role, "send", showing(a.book(tom, role)), ""))
	mine, next := a.myWay(samC, role), showing(a.book(tia, role))
	submit := func() resp {
		return a.do("POST", fmt.Sprintf("/api/learn/roles/%v/submit", role), map[string]any{"revision": mine["revision"], "versionId": mine["versionId"]}, "Cookie", samC)
	}
	publish := func(c string) func() resp { return func() resp { return a.judge(c, role, "publish", next, "") } }
	got := together(submit, publish(tia), publish(o.owner))
	if slices.Equal(got, []int{204, 204, 409}) {
		if s := standingOf(a.myWay(samC, role)); s != "submitted 10/10 v1" {
			t.Errorf("submitted: %s", s)
		}
	} else if slices.Equal(got, []int{204, 409, 409}) {
		if s := standingOf(a.myWay(samC, role)); s != "open 10/12 v2" {
			t.Errorf("not submitted: %s", s)
		}
		w = a.way(tom, role, sam)
		a.must(200, a.sign(tom, role, sam, w, theirs(w, 11, 12), nil))
		a.must(204, a.onward(samC, role, "submit"))
	} else {
		t.Fatalf("submit and two who publish: %v", got)
	}
	if n := a.count("SELECT count(*) FROM skillbook_versions WHERE state = 'published'"); n != 1 {
		t.Errorf("%d versions in use", n)
	}
	// One Owner certifies, the other sends back: one of both.
	page := a.way(o.owner, role, sam)
	judge := func(c, d string) func() resp {
		return func() resp { return a.decide(c, role, sam, d, page["revision"], "Because.") }
	}
	if got := together(judge(o.owner, "certify"), judge(ben, "return")); got[0] != 204 || got[1] != 409 {
		t.Errorf("certify and send back: %v", got)
	}
	if n := a.count("SELECT count(*) FROM work_role_events WHERE kind IN ('certified', 'returned')"); n != 1 {
		t.Errorf("%d decisions", n)
	}
}

// Qualified is kept the day the Path and each Simulation is done, wherever it was done and in whichever order, once, and
// whatever becomes of the Path. The pipeline names no Course to somebody who may not see it, and gives nobody access.
func TestQualifiedByWhatSomebodyDid(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	a := d.app
	x := d.analysts("SOC")
	first := a.publicCourse(d.admin, "first", oneFlagCourse())
	a.publicCourse(d.admin, "last", oneFlagCourse())
	a.publicCourse(d.admin, "third", oneFlagCourse())
	path := func(title string, courses ...string) any {
		r := a.must(200, a.do("POST", "/api/forge/paths", map[string]any{"draft": map[string]any{"title": title, "courses": courses}}, "Cookie", d.admin))
		a.must(200, a.do("POST", "/api/forge/paths/publish", map[string]any{"id": r["id"], "revision": 1, "draft": map[string]any{"title": title, "courses": courses}}, "Cookie", d.admin))
		return r["id"]
	}
	both := path("Two steps", "first", "last")
	lead := x.team.role("Lead")
	revision := func(role any) any {
		return a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", role), nil, "Cookie", x.owner))["revision"]
	}
	pipeline := func(cookie string, role, path any, scenarios ...any) resp {
		return a.do("POST", fmt.Sprintf("/api/work-roles/%v/pipeline", role), map[string]any{"pathId": path, "scenarioIds": scenarios, "revision": revision(role)}, "Cookie", cookie)
	}
	if r := pipeline(x.trainer, x.role, both); r.status != 403 {
		t.Errorf("a trainer sets the pipeline: %d", r.status)
	}
	choices := a.must(200, a.do("GET", "/api/org/choices", nil, "Cookie", x.owner))
	if s := fmt.Sprint(choices); !strings.Contains(s, "Two steps") || !strings.Contains(s, "Practice") {
		t.Fatalf("the choices: %s", s)
	}
	a.must(204, pipeline(x.owner, x.role, both, d.scenario))
	a.must(204, pipeline(x.owner, lead, both))
	if _, got := a.several(x.owner, x.at("/people"), map[string]any{"do": "assign", "targetId": lead, "people": chosen(x.person)}); got[0]["done"] != true {
		t.Fatal(got)
	}
	status := func(role any) string {
		var out []string
		w := a.myWay(x.learner, role)
		for _, s := range sliceOf(w["pipeline"].(map[string]any)["steps"]) {
			out = append(out, fmt.Sprint(s.(map[string]any)["status"]))
		}
		return fmt.Sprintf("%v %s", w["standing"].(map[string]any)["stage"], strings.Join(out, " "))
	}
	if got := status(x.role); got != "training not_started not_started not_started" {
		t.Fatal(got)
	}
	// The Simulation first, in a run for the same role. To take part is not enough: whoever runs it approves it.
	run := d.run(x.trainer, "Evening", map[string]any{"by": "role", "roleId": x.role}, x.person)
	approve := func(cookie string, person any) resp {
		return a.do("POST", run+"/approve", map[string]any{"personId": person, "approve": true}, "Cookie", cookie)
	}
	if r := approve(x.trainer, x.person); r.status != 409 {
		t.Errorf("approved before it began: %d %v", r.status, r.body)
	}
	d.up(x.trainer, run)
	if got := status(x.role); got != "training not_started not_started in_progress" {
		t.Error(got)
	}
	if r := approve(x.learner, x.person); r.status != 403 {
		t.Errorf("a participant approves themself: %d", r.status)
	}
	a.must(204, approve(x.trainer, x.person))
	if r := approve(x.trainer, x.person); r.status != 409 {
		t.Errorf("approved twice: %d", r.status)
	}
	ian, ianC := d.person("ian", true)
	own := d.run(ianC, "Together", map[string]any{"by": "named"}, ian)
	d.up(ianC, own)
	if r := a.do("POST", own+"/approve", map[string]any{"personId": ian, "approve": true}, "Cookie", ianC); r.status != 403 {
		t.Errorf("whoever runs it approves their own part: %d %v", r.status, r.body)
	}
	a.must(200, d.act(ianC, own, "end", nil))
	user := fmt.Sprintf("guildhallp%v", x.person)
	a.must(200, d.act(x.trainer, run, "end", nil))
	eventually(t, "the Range gone", func() bool { return d.seat(run, x.person)["rangeId"] == nil })
	// Then the second Course before the first.
	a.passOne(x.learner, user, "last")
	if got := status(x.role); got != "training not_started passed passed" {
		t.Error(got)
	}
	a.restart()
	eventually(t, "no Range in the way", func() bool {
		_, rs := a.list(x.learner, "/api/ranges")
		for _, r := range rs {
			a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", r["id"]), nil, "Cookie", x.learner)
		}
		return len(rs) == 0
	})
	a.passOne(x.learner, user, "first")
	for _, role := range []any{x.role, lead} {
		w := a.myWay(x.learner, role)
		if s := w["standing"].(map[string]any); s["stage"] != "qualified" || s["qualifiedAt"] == nil {
			t.Errorf("after the last step: %v", s)
		}
		n := 0
		for _, e := range sliceOf(w["history"]) {
			if e.(map[string]any)["kind"] == "qualified" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("Qualified %d times", n)
		}
	}
	day := a.myWay(x.learner, x.role)["standing"].(map[string]any)["qualifiedAt"]
	// The Path changes, a Course becomes Private, the approval is taken back: the day stays.
	a.setVisibility(d.admin, first, false)
	a.must(204, pipeline(x.owner, x.role, path("Other", "last", "third"), d.scenario))
	a.must(204, pipeline(x.owner, x.role, both, d.scenario))
	a.must(204, a.do("POST", run+"/approve", map[string]any{"personId": x.person, "approve": false}, "Cookie", x.trainer))
	s := a.myWay(x.learner, x.role)["standing"].(map[string]any)
	if s["stage"] != "qualified" || s["qualifiedAt"] != day || s["done"] != 2.0 {
		t.Errorf("after all that: %v", s)
	}
	// Somebody new: the Private Course has no name for them, nor for the Owner, who is told why nobody new can do it.
	_, sue := x.into(x.role, "sue@example.com")
	_, names := a.list(sue, "/api/learn/courses/first")
	for name, v := range map[string]any{"the learner": a.myWay(sue, x.role)["pipeline"], "the Owner": a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", x.role), nil, "Cookie", x.owner))["pipeline"]} {
		p := v.(map[string]any)
		step := sliceOf(p["steps"])[0].(map[string]any)
		if step["slug"] != nil || step["title"] != "" || p["path"] != "" || !strings.Contains(fmt.Sprint(step["blocked"]), "Private") {
			t.Errorf("%s reads %v (%v)", name, p, names)
		}
	}
	if r := a.learn(sue, "first"); r.status == 200 {
		t.Error("the pipeline gave access to a Private Course")
	}
	for _, p := range sliceOf(a.must(200, a.do("GET", "/api/org/choices", nil, "Cookie", x.owner))["paths"]) {
		if p.(map[string]any)["title"] == "Two steps" {
			t.Error("a Path with a Course they may not see is among the choices")
		}
	}
	// A trainer records somebody with a reason.
	sueID := a.personID(d.admin, "sue@example.com")
	if r := a.decideNow(x.trainer, x.role, sueID, "qualify", ""); r.status != 400 {
		t.Errorf("recorded without a reason: %d", r.status)
	}
	if r := a.decide(x.trainer, x.role, sueID, "qualify", 99, "On an old page."); r.status != 409 {
		t.Errorf("recorded on an old page: %d", r.status)
	}
	a.must(204, a.decideNow(x.trainer, x.role, sueID, "qualify", "Did it at another Organization."))
	if s := a.myWay(sue, x.role)["standing"].(map[string]any); s["stage"] != "qualified" {
		t.Error(s)
	}
	if r := a.decideNow(x.trainer, x.role, sueID, "qualify", "Again."); r.status != 409 {
		t.Errorf("recorded twice: %d", r.status)
	}
	// The same for somebody who did everything before they came to the role.
	late := x.team.role("Late")
	a.must(204, pipeline(x.owner, late, both))
	if _, got := a.several(x.owner, x.at("/people"), map[string]any{"do": "assign", "targetId": late, "people": chosen(x.person)}); got[0]["done"] != true {
		t.Fatal(got)
	}
	if got := status(late); got != "qualified passed passed" {
		t.Errorf("who did it before: %s", got)
	}
}

// A Simulation in a Skillbook is signed on a run of it the person took part in, from the run or from the Skillbook.
func TestASimulationIsSignedOnItsRun(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	a := d.app
	x := d.analysts("SOC")
	a.publish(x.trainer, x.owner, x.role, map[string]any{"section": "Runs", "text": "", "scenarioId": d.scenario}, map[string]any{"section": "Runs", "text": "Write it up."})
	a.openBook(x.trainer, x.learner, x.role, x.person)
	run := d.run(x.trainer, "Evening", map[string]any{"by": "role", "roleId": x.role}, x.person)
	id := strings.TrimPrefix(run, "/api/teach/simulations/")
	w := a.way(x.trainer, x.role, x.person)
	for _, sim := range []any{0, id2(id), 999} { // none, one that has not begun, one that is not
		if r := a.sign(x.trainer, x.role, x.person, w, theirs(w, 1, 1), map[string]any{"simulationId": sim}); r.status != 400 {
			t.Errorf("signed on %v: %d", sim, r.status)
		}
	}
	d.up(x.trainer, run)
	_, offered := a.list(x.trainer, "/api/org/simulations/"+id+"/items")
	if len(offered) != 1 || offered[0]["text"] != "Practice" || offered[0]["signed"] != false {
		t.Fatalf("what can be signed from the run: %v", offered)
	}
	if _, none := a.list(x.owner, "/api/org/simulations/"+id+"/items"); len(none) != 0 {
		t.Errorf("who trains nothing signs there: %v", none)
	}
	a.must(200, a.sign(x.trainer, x.role, x.person, w, []any{map[string]any{"id": offered[0]["id"], "meaning": offered[0]["meaning"]}}, map[string]any{"simulationId": id2(id)}))
	item := sliceOf(a.myWay(x.learner, x.role)["items"])[0].(map[string]any)
	if s, _ := item["signature"].(map[string]any); s["simulation"] != "Evening" || s["simulationId"] != id2(id) {
		t.Errorf("the signature: %v", item)
	}
	// To ask for another Scenario is to ask for something else, whatever the box says.
	now := showing(a.book(x.trainer, x.role))
	a.must(204, a.suggest(x.trainer, x.role, now, map[string]any{"id": item["id"], "scenarioId": 0, "text": "Run one of your own.", "asks": false}))
	if l := lineOf(showing(a.book(x.trainer, x.role)), item["id"]); l["change"] != "asks" || l["was"] != "Practice" {
		t.Errorf("another Scenario: %v", l)
	}
}

func id2(s string) float64 {
	var n float64
	fmt.Sscan(s, &n)
	return n
}

// Before Skillbooks there were Organizations, Work Roles and people in them, and Simulations under way: each stays as it
// was, and nobody is Qualified, certified or approved by the upgrade.
func TestSkillbooksLeaveAnOlderDatabaseAsItWas(t *testing.T) {
	t.Parallel()
	a := newEmptyApp(t)
	a.open()
	older, all := fstest.MapFS{}, os.DirFS("../db/schema")
	files, err := os.ReadDir("../db/schema")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Name() < "0019" {
			b, _ := os.ReadFile("../db/schema/" + f.Name())
			older[f.Name()] = &fstest.MapFile{Data: b}
		}
	}
	a.pool.UseSchema(older)
	if err := a.pool.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.sql("INSERT INTO people (id, email, password_hash) VALUES (1, 'ann@example.com', 'x'), (2, 'tom@example.com', 'x'), (3, 'sam@example.com', 'x')")
	a.sql("INSERT INTO organizations (id, name, key) VALUES (1, 'SOC', 'soc')")
	a.sql("INSERT INTO organizations (id, parent_id, name, key) VALUES (2, 1, 'Night shift', 'night shift')")
	a.sql("INSERT INTO organization_people (organization_id, person_id, owner) VALUES (1, 1, true), (1, 2, false), (1, 3, false), (2, 3, false)")
	a.sql("INSERT INTO work_roles (id, organization_id, name, key) VALUES (1, 1, 'Analyst', 'analyst')")
	a.sql("INSERT INTO work_roles (id, organization_id, name, key, kind) VALUES (2, 1, 'Night lead', 'night lead', 'certification')")
	a.sql("INSERT INTO work_role_trainers (work_role_id, person_id) VALUES (1, 2)")
	a.sql("INSERT INTO work_role_people (id, work_role_id, person_id, state) VALUES (1, 1, 3, 'active'), (2, 2, 2, 'requested')")
	a.sql("INSERT INTO work_role_events (role_person_id, kind, by_id, at) VALUES (1, 'assigned', 1, $1)", time.Now())
	a.sql("INSERT INTO scenarios (id, name, description, blueprint_id) VALUES (1, 'S', '', 1)")
	a.sql("INSERT INTO simulations (id, scenario_id, instructor_id, name, description, starts_at, state) VALUES (1, 1, 2, 'R', '', $1, 'live')", time.Now())
	a.sql("INSERT INTO simulation_seats (simulation_id, person_id, last_range) VALUES (1, 3, 7)")
	a.sql("INSERT INTO api_keys (id, person_id, name, hash, expires_at, opens) VALUES (1, 1, 'ci', 'x', $1, 'org')", time.Now().Add(time.Hour))
	tables, err := a.pool.Tables(t.Context(), a.pool)
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]string{
		"work_roles":       "id, organization_id, level_id, name, key, description, category, kind, path_id, archived_at, revision",
		"work_role_people": "id, work_role_id, person_id, state, revision, skillbook, qualified_at",
		"simulation_seats": "simulation_id, person_id, access, range_id, last_range, problem, retry_at, removal_stalled, feedback, reviewed_at",
	}
	rows := func() string {
		var out []string
		for _, name := range tables {
			if name != "schema_version" {
				cols := columns[name]
				if cols == "" {
					cols = "*"
				}
				out = append(out, name+": "+strings.Join(slices.Sorted(slices.Values(a.dbRows("SELECT "+cols+" FROM "+name))), "\n"))
			}
		}
		return strings.Join(out, "\n")
	}
	before := rows()
	a.pool.UseSchema(all)
	if err := a.pool.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rows(); after != before {
		t.Fatalf("the upgrade changed\n%s\nto\n%s", before, after)
	}
	for _, x := range []string{"work_role_people WHERE qualified_at IS NOT NULL OR certified_at IS NOT NULL OR version_id IS NOT NULL OR skillbook <> 'closed'", "simulation_seats WHERE approved_at IS NOT NULL",
		"work_roles WHERE builds_on IS NOT NULL", "skillbook_versions", "skillbook_items", "skillbook_lines", "skillbook_signatures", "skillbook_editors", "work_role_scenarios", "readiness_targets"} {
		if n := a.count("SELECT count(*) FROM " + x); n != 0 {
			t.Errorf("after the upgrade: %d %s", n, x)
		}
	}
}
