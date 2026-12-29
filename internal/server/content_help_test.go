package server_test

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The tests write content into a folder of their own (a.content, which starts with the starter content), as an Author
// keeps it on their machine, and upload it to the Forge.

// copyStarter puts the starter repository's content in dir.
func copyStarter(t *testing.T, dir string) {
	t.Helper()
	for _, top := range []string{"blueprints", "courses", "ansible"} {
		if err := os.CopyFS(filepath.Join(dir, top), os.DirFS(filepath.Join("..", "..", "starter", top))); err != nil {
			t.Fatal(err)
		}
	}
}

// post sends raw as the body, as an upload does.
func (a *app) post(cookie, path string, raw []byte) (int, []byte) {
	a.t.Helper()
	req, _ := http.NewRequest("POST", a.url+path, bytes.NewReader(raw))
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var b bytes.Buffer
	b.ReadFrom(res.Body)
	return res.StatusCode, b.Bytes()
}

// upload saves one project of the content folder, "courses/x" or "blueprints/x", with the roles and templates beside
// it. The answer's body is the project it became.
func (a *app) upload(cookie, project string) resp {
	a.t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	disk := os.DirFS(a.content)
	for _, top := range []string{project, "ansible", "templates"} {
		if top != project && strings.HasPrefix(project, "courses/") {
			continue
		}
		err := fs.WalkDir(disk, top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if p == top {
					return nil // not there
				}
				return err
			}
			b, err := fs.ReadFile(disk, p)
			if err != nil {
				return err
			}
			if err := w.WriteHeader(&tar.Header{Name: p, Mode: 0o644, Size: int64(len(b))}); err != nil {
				return err
			}
			_, err = w.Write(b)
			return err
		})
		if err != nil {
			a.t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		a.t.Fatal(err)
	}
	archive := buf.Bytes()
	status, b := a.post(cookie, "/api/forge/archives", archive)
	out := resp{status: status}
	if status == 409 && json.Unmarshal(b, &out.body) == nil && out.body["code"] == "moved" { // on top of what is there
		q := url.Values{}
		for _, m := range sliceOf(out.body["moved"]) {
			m := m.(map[string]any)
			q.Add("base", fmt.Sprintf("%v@%v", m["project"], m["revision"]))
		}
		status, b = a.post(cookie, "/api/forge/archives?"+q.Encode(), archive)
		out = resp{status: status}
	}
	if status != 200 {
		json.Unmarshal(b, &out.body)
		return out
	}
	var list []map[string]any
	json.Unmarshal(b, &list)
	if len(list) != 1 {
		a.t.Fatalf("the upload of %s: %s", project, b)
	}
	out.body = list[0]
	return out
}

// freeze uploads a project of the content folder and makes a release of it.
func (a *app) freeze(cookie, project string) resp {
	a.t.Helper()
	up := a.upload(cookie, project)
	if up.status != 200 {
		return up
	}
	return a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", up.body["projectId"]), map[string]any{"base": up.body["revision"]}, "Cookie", cookie)
}

// step takes a release one step of its review: submit, code, approve, publish or return.
func (a *app) step(cookie string, id any, step string, body map[string]any) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/forge/releases/%v/review/%s", id, step), body, "Cookie", cookie)
}

// inReview uploads a project of the content folder, makes a release of it and sends it to review. The answer's body is
// the release.
func (a *app) inReview(cookie, project string) resp {
	a.t.Helper()
	r := a.freeze(cookie, project)
	if r.status != 200 || r.body["state"] == "review" {
		return r
	}
	return a.step(cookie, r.body["id"], "submit", map[string]any{"note": ""})
}

// submit sends a Range design of the content folder to review; submitCourse, a Course.
func (a *app) submit(cookie, folder string) resp {
	a.t.Helper()
	return a.inReview(cookie, "blueprints/"+folder)
}

func (a *app) submitCourse(cookie, folder string) resp {
	a.t.Helper()
	return a.inReview(cookie, "courses/"+folder)
}

// submitFolder is submitCourse, which must work, and returns the new Course version's ID.
func (a *app) submitFolder(cookie, folder string) int64 {
	a.t.Helper()
	r := a.submitCourse(cookie, folder)
	if r.status != 200 {
		a.t.Fatalf("a release of %s: %d %v", folder, r.status, r.body)
	}
	return int64(r.body["courseId"].(float64))
}

// submitted sends every Range design in the content folder to review, the starter content's to start with, and returns
// the Blueprints by slug. Every limit is off, as on a fresh install.
func (a *app) submitted(cookie string) map[string]map[string]any {
	a.t.Helper()
	entries, err := os.ReadDir(filepath.Join(a.content, "blueprints"))
	if err != nil {
		a.t.Fatal(err)
	}
	for _, e := range entries {
		// What the folder holds is published already.
		if r := a.submit(cookie, e.Name()); r.status != 200 && !(r.status == 409 && strings.HasPrefix(fmt.Sprint(r.body["error"]), "Nothing in it changed")) {
			a.t.Fatalf("submit %s: %d %v", e.Name(), r.status, r.body)
		}
	}
	_, bs := a.blueprints(cookie)
	return bs
}

// releaseOf is the release a Blueprint or Course version belongs to.
func (a *app) releaseOf(column string, id any) int64 {
	a.t.Helper()
	var out int64
	if err := a.pool.QueryRowContext(a.t.Context(), "SELECT id FROM releases WHERE "+column+" = "+fmt.Sprint(id)).Scan(&out); err != nil {
		a.t.Fatalf("the release of %s %v: %v", column, id, err)
	}
	return out
}

// approve approves release id as the person is shown it, saying why when its test runs did not pass.
func (a *app) approve(cookie string, id any, rank string) resp {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/forge/releases/%v", id), nil, "Cookie", cookie)
	return a.step(cookie, id, "approve", map[string]any{"digest": r.body["digest"], "rank": rank, "reason": "tested before"})
}

func (a *app) approveBlueprint(cookie string, id any, rank string) resp {
	a.t.Helper()
	return a.approve(cookie, a.releaseOf("blueprint_id", id), rank)
}

// approveCourse approves a Course version. An Exam's Range designs must be Private, and are made so; the test whose
// matter that is approves the release itself.
func (a *app) approveCourse(cookie string, id any) resp {
	a.t.Helper()
	a.sql(`INSERT INTO blueprint_settings (slug, public) SELECT d.slug, false FROM course_designs d JOIN courses c ON c.id = d.course_id
		WHERE c.id = $1 AND c.style = 'exam' ON CONFLICT (slug) DO UPDATE SET public = false`, id)
	return a.approve(cookie, a.releaseOf("course_id", id), "")
}

// writeCourse writes files into courses/<folder>/ in the content folder, replacing what is there.
func (a *app) writeCourse(folder string, files map[string]string) {
	a.t.Helper()
	dir := filepath.Join(a.content, "courses", folder)
	os.RemoveAll(dir)
	for p, body := range files {
		f := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			a.t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			a.t.Fatal(err)
		}
	}
}

// secondPerson turns the rule that someone else approves a release on or off. newApp turns it off.
func (a *app) secondPerson(on bool) {
	a.t.Helper()
	a.second = on
	a.sql("UPDATE settings SET second_person = $1", on)
}

// instructorKeys lets Instructors have the key of their own Ludus user, or not, which is so on a new install.
func (a *app) instructorKeys(on bool) {
	a.t.Helper()
	a.sql("UPDATE settings SET instructor_keys = $1", on)
}

// author adds a person with the Author role.
func (a *app) author(email string) string {
	a.t.Helper()
	cookie := a.addPerson(email, false, false)
	a.sql("UPDATE people SET is_author = $1 WHERE email = $2", true, email)
	return cookie
}

func strs(v any) []string {
	var out []string
	for _, x := range sliceOf(v) {
		out = append(out, fmt.Sprint(x))
	}
	return slices.Clip(out)
}

// published sends Range designs of the content folder to review and approves them, so Courses may launch them.
func (a *app) published(cookie string, designs ...string) {
	a.t.Helper()
	for _, d := range designs {
		if r := a.approve(cookie, a.must(200, a.submit(cookie, d))["id"], "E"); r.status != 200 {
			a.t.Fatalf("publish %s: %d %v", d, r.status, r.body)
		}
	}
}
