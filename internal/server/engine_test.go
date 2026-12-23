package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// check returns one row of the Admin page Ludus's checklist.
func (a *app) check(cookie, name string) map[string]any {
	a.t.Helper()
	page, _ := a.link(cookie)
	for _, c := range page["checks"].([]any) {
		if c := c.(map[string]any); c["name"] == name {
			return c
		}
	}
	a.t.Fatalf("no %q check", name)
	return nil
}

func verbOf(id string) string { return id[strings.LastIndex(id, "/")+1:] }

// ids are the activity IDs of a context activity list.
func ids(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			id, _ := m["id"].(string)
			out = append(out, id)
		}
	}
	return out
}

// jsonEqual compares two values as JSON documents.
func jsonEqual(a, b any) bool {
	var x, y any
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	json.Unmarshal(ab, &x)
	json.Unmarshal(bb, &y)
	return string(mustJSON(x)) == string(mustJSON(y))
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// approvedBox approves a second Blueprint, box, beside kali-desktop.
func (a *app) approvedBox(admin string) {
	a.t.Helper()
	a.writeBlueprint("box", "debian-13-x64-server-template")
	if r := a.submit(admin, "box"); r.status != 200 {
		a.t.Fatalf("submit box: %d %v", r.status, r.body)
	}
	_, bs := a.blueprints(admin)
	a.testDeploy(admin, bs["box"]["id"])
	if r := a.approveBlueprint(admin, bs["box"]["id"], "E"); r.status != 200 {
		a.t.Fatalf("approve box: %d %v", r.status, r.body)
	}
	a.installAll(admin)
}

// newVersion approves files as the next version of slug and returns its ID.
func (a *app) newVersion(admin, slug string, files map[string]string) any {
	a.t.Helper()
	a.writeCourse(slug, files)
	id := a.submitFolder(admin, slug)
	if r := a.approveCourse(admin, id); r.status != 200 {
		a.t.Fatalf("approve %s: %d %v", slug, r.status, r.body)
	}
	return id
}

// ranked is each Scoreboard of slug the person reads (of the Course version id when non-zero; only Assignment asg's
// when it is non-nil), each entry as "rank email points at", then to staff each unit's source Attempt as "unit#id".
func (a *app) ranked(cookie, slug string, id, asg any) []string {
	a.t.Helper()
	path := "/api/learn/courses/" + slug + "/scoreboards"
	if id != nil {
		path += fmt.Sprintf("?version=%v", id)
	}
	status, list := a.list(cookie, path)
	if status != 200 {
		a.t.Fatalf("the boards: %d", status)
	}
	var out []string
	for _, b := range list {
		if asg != nil && b["assignmentId"] != asg {
			continue
		}
		for _, e := range b["entries"].([]any) {
			e := e.(map[string]any)
			row := fmt.Sprintf("%v %v %v %v", e["rank"], e["email"], e["points"], e["at"])
			for _, s := range sliceOf(e["sources"]) {
				s := s.(map[string]any)
				row += fmt.Sprintf(" %v#%v", s["unit"], s["attemptId"])
			}
			out = append(out, row)
		}
	}
	return out
}

// at is the time the board shows for an Attempt: when it was made, as the Course page shows it, on the version shown
// or an earlier one.
func (a *app) attemptAt(cookie, slug string, id any) string {
	a.t.Helper()
	u := a.unit(cookie, slug)
	for _, x := range append(sliceOf(u["attempts"]), sliceOf(u["earlierAttempts"])...) {
		if x := x.(map[string]any); x["id"] == id {
			return fmt.Sprint(x["createdAt"])
		}
	}
	a.t.Fatalf("no Attempt %v", id)
	return ""
}

// said is one statement Guildhall keeps: its verb by the last word of its IRI, and lms when Guildhall wrote it as the LMS.
type said struct {
	id, reg, session, verb string
	au                     int
	lms                    bool
	body                   map[string]any
}

// statements are all the statements Guildhall keeps, in order.
func (a *app) statements() []said {
	a.t.Helper()
	rows, err := a.pool.QueryContext(context.Background(), `SELECT s.id, r.code, s.session, s.verb, s.au_index, s.lms, s.body
		FROM cmi5_statements s JOIN registrations r ON r.id = s.registration_id ORDER BY s.seq`)
	if err != nil {
		a.t.Fatal(err)
	}
	defer rows.Close()
	var out []said
	for rows.Next() {
		var s said
		var body string
		if err := rows.Scan(&s.id, &s.reg, &s.session, &s.verb, &s.au, &s.lms, &body); err != nil {
			a.t.Fatal(err)
		}
		s.verb = verbOf(s.verb)
		if err := json.Unmarshal([]byte(body), &s.body); err != nil {
			a.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		a.t.Fatal(err)
	}
	return out
}

// bodies are the bodies of all statements.
func (a *app) bodies() (out []any) {
	a.t.Helper()
	for _, s := range a.statements() {
		out = append(out, s.body)
	}
	return out
}

// statementsOf are the statements of a verb.
func (a *app) statementsOf(verb string) []said {
	a.t.Helper()
	return slices.DeleteFunc(a.statements(), func(s said) bool { return s.verb != verb })
}

// signed are the statements of the one sign-off there is: its decision on the Exam, and each Range Unit's own result.
func (a *app) signed() (decision said, units []said) {
	a.t.Helper()
	all := a.statementsOf("scored")
	if len(all) == 0 || all[0].au != -1 || slices.ContainsFunc(all[1:], func(s said) bool { return s.au == -1 }) {
		a.t.Fatalf("not one decision, first: %v", all)
	}
	return all[0], all[1:]
}

// verbs are the verbs of the statements AUs made, in order.
func (a *app) verbs() []string {
	a.t.Helper()
	var out []string
	for _, s := range a.statements() {
		if !s.lms {
			out = append(out, s.verb)
		}
	}
	return out
}

// laid is one launch as Guildhall keeps it, with its session's ID.
type laid struct {
	id, course                       int64
	au                               int
	reg, actor, mode, state, session string
}

// launches are all launches Guildhall keeps, in order.
func (a *app) launches() []laid {
	a.t.Helper()
	rows, err := a.pool.QueryContext(context.Background(), `SELECT l.id, r.course_id, l.au_index, r.code, p.name, l.mode, l.state, l.session
		FROM launches l JOIN registrations r ON r.id = l.registration_id JOIN actors p ON p.person_id = r.person_id ORDER BY l.id`)
	if err != nil {
		a.t.Fatal(err)
	}
	defer rows.Close()
	var out []laid
	for rows.Next() {
		var l laid
		var session db.JSON
		if err := rows.Scan(&l.id, &l.course, &l.au, &l.reg, &l.actor, &l.mode, &l.state, &session); err != nil {
			a.t.Fatal(err)
		}
		l.session = fmt.Sprint(get(map[string]any{"session": decoded(session)}, "session", "id"))
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		a.t.Fatal(err)
	}
	return out
}

// openLaunches are the launches with an open session.
func (a *app) openLaunches() []laid {
	return slices.DeleteFunc(a.launches(), func(l laid) bool { return l.state != "active" })
}

// kept sums up everything an AU can change: the statements and documents of every registration, and each session as it
// stands. Two equal answers mean nothing was taken in between.
func (a *app) kept() string {
	a.t.Helper()
	return fmt.Sprint(a.dbRows("SELECT seq, id, body FROM cmi5_statements ORDER BY seq"),
		a.dbRows("SELECT registration_id, resource, activity, agent, context_registration, doc_id, content_type, content FROM cmi5_documents ORDER BY 1, 2, 3, 4, 5, 6"),
		a.dbRows("SELECT id, state, session FROM launches ORDER BY id"), a.dbRows("SELECT person_id, preferences FROM actors ORDER BY person_id"))
}

// sliceOf is v as a list, empty when it is none.
func sliceOf(v any) []any { l, _ := v.([]any); return l }

const (
	moveOnCategory = "https://w3id.org/xapi/cmi5/context/categories/moveon"
	masteryExt     = "https://w3id.org/xapi/cmi5/context/extensions/masteryscore"
)

// within bounds each wait of a test for something that must happen.
const within = 10 * time.Second

// carryCourse is a one-Range-Unit Course whose unit one launches blueprint; more adds more units after it.
func carryCourse(title, blueprint string, more ...string) map[string]string {
	units := "  - key: one\n    title: One\n    blueprint: " + blueprint + "\n    instructions: one.md\n    checks:\n      - {key: fixed, kind: flag, description: Fixed, points: 10, answer: abc}\n"
	for _, k := range more {
		units += "  - key: " + k + "\n    title: " + k + "\n    blueprint: kali-desktop\n    instructions: one.md\n    checks:\n      - {key: fixed, kind: flag, description: Fixed, points: 10, answer: abc}\n"
	}
	return map[string]string{"course.yml": "title: " + title + "\nunits:\n" + units, "one.md": "Find the flag.\n"}
}

func get(m any, path ...string) any {
	for _, p := range path {
		mm, ok := m.(map[string]any)
		if !ok {
			return nil
		}
		m = mm[p]
	}
	return m
}
