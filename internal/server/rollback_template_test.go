package server_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// boxedNext changes the folder template's content, submits boxed, approves the new template version and returns it.
func (a *app) boxedNext(cookie, content string) map[string]any {
	a.t.Helper()
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(string) string { return content }})
	if r := a.submit(cookie, "boxed"); r.status != 200 {
		a.t.Fatalf("submit: %d %v", r.status, r.body)
	}
	rows := a.dependencyRows(cookie, "template", "box-x64-template")
	d := rows[len(rows)-1]
	if r := a.approveDependency(cookie, d["id"]); r.status != 204 {
		a.t.Fatalf("approve the template version: %d %v", r.status, r.body)
	}
	return a.dependencyRows(cookie, "template", "box-x64-template")[len(rows)-1]
}

// failedReplacement installs d while Ludus fails the upload after deleting the template there.
func (a *app) failedReplacement(cookie string, d map[string]any) {
	a.t.Helper()
	a.ludus.FailOnce("PUT", "/api/v2/templates", "")
	if r := a.install(cookie, d["id"]); r.status < 500 {
		a.t.Fatalf("install while Ludus fails: %d %v", r.status, r.body)
	}
}

// refusedAsHistory checks that installing d is refused as history, with no write to Ludus.
func (a *app) refusedAsHistory(cookie string, d map[string]any) {
	a.t.Helper()
	before := len(a.ludus.Calls())
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", d["id"]), reviewedBody(d), "Cookie", cookie); r.status != 409 || r.body["code"] != "historical_dependency" {
		a.t.Fatalf("install of version %v: %d %v", d["id"], r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		a.t.Fatalf("a refused install changed Ludus: %v", got)
	}
}

// restoredTo checks that installing d puts back its stored copy and records it the installed version.
func (a *app) restoredTo(cookie string, d map[string]any, content string) {
	a.t.Helper()
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", d["id"]), reviewedBody(d), "Cookie", cookie); r.status != 204 {
		a.t.Fatalf("restore %v: %d %v", d["id"], r.status, r.body)
	}
	in := a.ludus.Installs()
	if last := in[len(in)-1]; last.Name != "box-x64-template" || last.Files["http/preseed.cfg"] != content {
		a.t.Fatalf("restored: %+v", last)
	}
	if got := a.installedRows(cookie, "template", "box-x64-template"); !slices.Equal(got, []any{d["id"]}) {
		a.t.Fatalf("installed after the restore: %v", got)
	}
}

// Only the template removed last restores: an earlier version replaced before is history, and the removed one stays
// the one to restore after later attempts fail without deleting anything.
func TestOnlyTheTemplateRemovedLastIsRestored(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	a.ludus.FinishBuild("box-x64-template")
	v3 := a.boxedNext(admin, "v3\n")
	a.failedReplacement(admin, v3) // deletes v2, then the upload fails
	a.failedReplacement(admin, v3) // a later attempt: nothing left to delete, and the upload fails again
	rows := a.dependencyRows(admin, "template", "box-x64-template")
	if rows[0]["historical"] != true || rows[0]["restores"] != false || rows[1]["restores"] != true || rows[1]["historical"] != false || rows[2]["historical"] != false {
		t.Fatalf("versions after the failed replacements: %v", rows)
	}
	a.refusedAsHistory(admin, rows[0])
	a.restoredTo(admin, rows[1], "v2\n")
	// Restored, v2 is the current copy again: v1 stays history, and v3 can still replace it.
	rows = a.dependencyRows(admin, "template", "box-x64-template")
	if rows[1]["restores"] != false || rows[0]["historical"] != true || rows[2]["historical"] != false {
		t.Fatalf("versions after the restore: %v", rows)
	}
}

// A folder template an install that was cut off may have deleted (installed_unsure) is the current copy,
// though a newer version was replaced: Install restores it when Ludus holds none.
func TestAnUncertainOlderTemplateIsStillRestored(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	a.sql("UPDATE dependencies SET status = 'replaced', installed_at = NULL WHERE id = $1", v2["id"])
	a.sql("UPDATE dependencies SET status = 'approved', installed_unsure = true WHERE id = $1", v1["id"])
	a.ludus.RemoveTemplate("box-x64-template")
	rows := a.dependencyRows(admin, "template", "box-x64-template")
	if rows[0]["historical"] != false || rows[1]["historical"] != true {
		t.Fatalf("versions: %v", rows)
	}
	a.refusedAsHistory(admin, rows[1])
	a.restoredTo(admin, rows[0], "v1\n")
}

// Only one removal is ever the one to restore: a marker left on an earlier version, even dated later than the last
// removal, never authorizes its archive.
func TestAnEarlierRemovalNeverWinsTheRestore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	a.ludus.FinishBuild("box-x64-template")
	a.sql("UPDATE dependencies SET removed_at = $2 WHERE id = $1", v1["id"], db.At(time.Now().Add(time.Hour))) // as if the clock stepped back
	v3 := a.boxedNext(admin, "v3\n")
	a.failedReplacement(admin, v3)
	rows := a.dependencyRows(admin, "template", "box-x64-template")
	a.refusedAsHistory(admin, rows[0])
	// Equal markers authorize neither.
	a.sql("UPDATE dependencies SET removed_at = (SELECT removed_at FROM dependencies WHERE id = $2) WHERE id = $1", v1["id"], v2["id"])
	rows = a.dependencyRows(admin, "template", "box-x64-template")
	a.refusedAsHistory(admin, rows[0])
	a.refusedAsHistory(admin, rows[1])
	a.sql("UPDATE dependencies SET removed_at = NULL WHERE id = $1", v1["id"])
	a.restoredTo(admin, a.dependencyRows(admin, "template", "box-x64-template")[1], "v2\n")
}

// Restore checks Ludus under the lock: a template of that name put there after the failure is not Guildhall's, so Restore
// refuses and writes nothing.
func TestRestoreRefusesWhileAnOutsideTemplateHoldsTheName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	a.failedReplacement(admin, v2)
	a.ludus.AddTemplate("box-x64-template")
	v1 = a.dependencyRows(admin, "template", "box-x64-template")[0]
	if v1["restores"] != true {
		t.Fatalf("v1: %v", v1)
	}
	before := len(a.ludus.Calls())
	r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), reviewedBody(v1), "Cookie", admin)
	if r.status != 409 || !strings.Contains(r.body["error"].(string), "not one that Guildhall installed") {
		t.Fatalf("restore with an outside copy: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("Ludus calls: %v", got)
	}
}

// A template of the name that appears on Ludus during a Restore, up to the upload itself, is never overwritten or
// taken as Guildhall's: Ludus refuses the upload without force, Install answers 409 and installs, builds and records
// nothing, the next install of another version leaves that template alone, and the removed version restores once
// the name is free again.
func TestRestoreRefusesAnOutsideTemplateArrivingDuringTheUpload(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	a.failedReplacement(admin, v2)
	v1 = a.row(admin, v1["id"])
	installs := len(a.ludus.Installs())
	before := len(a.ludus.Calls())
	reached, release := a.ludus.HoldRequest("PUT", "/api/v2/templates") // the final write
	defer release()
	first := make(chan resp, 1)
	body := reviewedBody(v1)
	go func() {
		first <- a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), body, "Cookie", admin)
	}()
	a.awaitHold(reached, first)
	a.ludus.AddTemplate("box-x64-template") // someone else's, outside Guildhall
	release()
	if r := <-first; r.status != 409 {
		t.Fatalf("restore over a template that arrived: %d %v", r.status, r.body)
	}
	if got := a.ludus.Installs(); len(got) != installs {
		t.Fatalf("installed over it: %+v", got[installs:])
	}
	if got := changes(a.ludus.Calls()[before:]); slices.Contains(got, "POST /templates") {
		t.Fatalf("built: %v", got)
	}
	if d := a.row(admin, v1["id"]); d["restores"] != true || d["installed"] != false {
		t.Fatalf("v1 after the refusal: %v", d)
	}
	// The template is not Guildhall's: installing v2 neither deletes nor overwrites it.
	before = len(a.ludus.Calls())
	if r := a.install(admin, v2["id"]); r.status != 409 {
		t.Fatalf("install v2 over the outside template: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("Ludus calls: %v", got)
	}
	a.ludus.RemoveTemplate("box-x64-template")
	a.restoredTo(admin, a.row(admin, v1["id"]), "v1\n")
}

// A Build again sent from a page that showed v1 installed, after another Admin's replacement deleted v1 and failed,
// carries the same replacing and affects as a Restore: it is refused before any write, and only a Restore the Admin
// confirmed puts v1 back.
func TestAStaleBuildAgainNeverRestoresATemplate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	a.ludus.FailOnce("POST", "/api/v2/templates", "")
	if r := a.install(admin, v1["id"]); r.status < 500 {
		t.Fatalf("install while the build is refused: %d %v", r.status, r.body)
	}
	stale := reviewedBody(a.dependencyRows(admin, "template", "box-x64-template")[0]) // Build again, as the page showed it
	v2 := a.boxedNext(admin, "v2\n")
	a.failedReplacement(admin, v2)
	before := len(a.ludus.Calls())
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), stale, "Cookie", admin); r.status != 409 {
		t.Fatalf("stale Build again: %d %v", r.status, r.body)
	}
	if r := a.install(admin, v1["id"]); r.status != 409 { // no review at all
		t.Fatalf("restore without a review: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("Ludus calls: %v", got)
	}
	a.restoredTo(admin, a.dependencyRows(admin, "template", "box-x64-template")[0], "v1\n")
}

// After a failed template replacement the Blueprints on the removed version are told how to bring a copy back, not
// that their Ranges run another installed one.
func TestABlueprintOnARemovedTemplateIsToldToRestoreIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	a.failedReplacement(admin, v2)
	first := a.blueprintVersions(admin, "boxed")[0]
	w := strings.Join(toStrings(first["warnings"]), " ")
	if strings.Contains(w, "which its Ranges now run") || !strings.Contains(w, "Restore on Ludus") {
		t.Fatalf("warnings of boxed v1: %s", w)
	}
}

// boxedElsewhere writes Blueprint slug on the folder template box with content, submits it, and approves the new
// template version, which it returns approved and not installed: the caller installs it, or fails its install.
func (a *app) boxedElsewhere(cookie, slug, content string) map[string]any {
	a.t.Helper()
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(string) string { return content }})
	a.writeBlueprint(slug, "box-x64-template")
	if r := a.submit(cookie, slug); r.status != 200 {
		a.t.Fatalf("submit %s: %d %v", slug, r.status, r.body)
	}
	rows := a.dependencyRows(cookie, "template", "box-x64-template")
	d := rows[len(rows)-1]
	if r := a.approveDependency(cookie, d["id"]); r.status != 204 {
		a.t.Fatalf("approve the template version: %d %v", r.status, r.body)
	}
	return a.dependencyRows(cookie, "template", "box-x64-template")[len(rows)-1]
}

// submittedOnLudusCopy moves the folder template box away, so Submit of Blueprint slug finds box-x64-template on Ludus
// and records that copy, and puts the folder back. It returns the Candidate's ID and the row of the copy it recorded.
func (a *app) submittedOnLudusCopy(cookie, slug string) (any, map[string]any) {
	a.t.Helper()
	folder, away := filepath.Join(a.content, "templates", "box"), filepath.Join(a.t.TempDir(), "box")
	if err := os.Rename(folder, away); err != nil {
		a.t.Fatal(err)
	}
	a.writeBlueprint(slug, "box-x64-template")
	if r := a.submit(cookie, slug); r.status != 200 {
		a.t.Fatalf("submit %s: %d %v", slug, r.status, r.body)
	}
	if err := os.Rename(away, folder); err != nil {
		a.t.Fatal(err)
	}
	for _, d := range a.dependencyRows(cookie, "template", "box-x64-template") {
		if d["origin"] != "folder" {
			return a.blueprintVersions(cookie, slug)[0]["id"], d
		}
	}
	a.t.Fatalf("Submit did not record the template on Ludus: %v", a.dependencyRows(cookie, "template", "box-x64-template"))
	return nil, nil
}

// approvedOnLudusCopy is submittedOnLudusCopy with the Blueprint approved.
func (a *app) approvedOnLudusCopy(cookie, slug string) (any, map[string]any) {
	a.t.Helper()
	id, d := a.submittedOnLudusCopy(cookie, slug)
	if r := a.approveBlueprint(cookie, id, "E"); r.status != 200 {
		a.t.Fatalf("approve %s: %d %v", slug, r.status, r.body)
	}
	return id, d
}

// row is the current row of Dependency id.
func (a *app) row(cookie string, id any) map[string]any {
	a.t.Helper()
	for _, d := range a.dependencyRows(cookie, "template", "box-x64-template") {
		if d["id"] == id {
			return d
		}
	}
	a.t.Fatalf("no template row %v", id)
	return nil
}

// refusedEvenBare checks that d is history and not installed, and that Install refuses it, bare and reviewed, with no
// write to Ludus.
func (a *app) refusedEvenBare(cookie string, d map[string]any) {
	a.t.Helper()
	if d["historical"] != true || d["installed"] != false {
		a.t.Fatalf("a replaced version: %v", d)
	}
	before := len(a.ludus.Calls())
	if r := a.install(cookie, d["id"]); r.status != 409 || r.body["code"] != "historical_dependency" {
		a.t.Fatalf("bare install of %v: %d %v", d["id"], r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		a.t.Fatalf("a refused install changed Ludus: %v", got)
	}
	a.refusedAsHistory(cookie, d)
}

// A copy on Ludus approved while a folder version of its name is installed runs that version: when a replacement
// deletes it and fails, its Blueprint is told it cannot launch and is refused, the copy is never built, and Restore
// brings the removed folder version back.
func TestALudusCopyApprovedOverAnInstalledFolderTemplateFollowsIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	other, seen := a.approvedOnLudusCopy(admin, "other")
	v2 := a.boxedNext(admin, "v2\n")
	if v2 = a.row(admin, v2["id"]); !slices.Contains(toStrings(v2["affects"]), "other v1.0.0") {
		t.Fatalf("installing v2 affects: %v", v2["affects"])
	}
	a.failedReplacement(admin, v2) // deletes v1, then the upload fails
	if w := strings.Join(toStrings(a.blueprintVersions(admin, "other")[0]["warnings"]), " "); !strings.Contains(w, "cannot launch") || !strings.Contains(w, "Restore on Ludus") {
		t.Fatalf("other's warnings: %s", w)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": other}, "Cookie", admin); r.status != 409 {
		t.Fatalf("launch with no copy on Ludus: %d %v", r.status, r.body)
	}
	a.refusedEvenBare(admin, a.row(admin, seen["id"]))
	if d := a.row(admin, v1["id"]); d["restores"] != true {
		t.Fatalf("v1 after the failed replacement: %v", d)
	}
	a.restoredTo(admin, a.row(admin, v1["id"]), "v1\n")
	a.ludus.FinishBuild("box-x64-template")
	a.launch(admin, map[string]any{"blueprintId": other})
}

// A copy on Ludus recorded after a newer folder version was approved is no newer version itself: the folder version
// still installs, affects the copy's Blueprint, and after its build is refused, the copy is never built over it and the
// folder version can be built again.
func TestALudusCopyRecordedAfterANewerFolderVersionNeverBlocksIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	other, seen := a.approvedOnLudusCopy(admin, "other")
	if v2 = a.row(admin, v2["id"]); v2["historical"] != false || !slices.Contains(toStrings(v2["affects"]), "other v1.0.0") {
		t.Fatalf("v2 after the copy was recorded: %v", v2)
	}
	a.ludus.FailOnce("POST", "/api/v2/templates", "")
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(v2), "Cookie", admin); r.status < 500 {
		t.Fatalf("install v2 while the build is refused: %d %v", r.status, r.body)
	}
	a.refusedEvenBare(admin, a.row(admin, seen["id"]))
	if r := a.install(admin, v2["id"]); r.status != 204 { // Build again
		t.Fatalf("build v2 again: %d %v", r.status, r.body)
	}
	a.ludus.FinishBuild("box-x64-template")
	a.launch(admin, map[string]any{"blueprintId": other})
}

// A template Submit found on Ludus under a folder template's name is a version of that name too: once a folder
// version replaced it, it is history, never built again, and its Blueprints launch only while Ludus holds a copy
// Guildhall installed.
func TestATemplateSeenOnLudusIsHistoryOnceReplaced(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	other, seen := a.approvedOnLudusCopy(admin, "other")
	// A folder version replaces both; its build is refused, so Ludus holds it unbuilt.
	v2 := a.boxedNext(admin, "v2\n")
	a.ludus.FailOnce("POST", "/api/v2/templates", "")
	if r := a.install(admin, v2["id"]); r.status < 500 {
		t.Fatalf("install v2 while the build is refused: %d %v", r.status, r.body)
	}
	a.refusedEvenBare(admin, a.row(admin, seen["id"]))
	a.refusedEvenBare(admin, a.row(admin, v1["id"]))
	a.ludus.FinishBuild("box-x64-template")
	// A later replacement deletes v2 and fails: the other Blueprint cannot launch until v2 is restored.
	v3 := a.boxedNext(admin, "v3\n")
	a.failedReplacement(admin, v3)
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": other}, "Cookie", admin); r.status != 409 {
		t.Fatalf("launch with no copy on Ludus: %d %v", r.status, r.body)
	}
	for _, d := range a.dependencyRows(admin, "template", "box-x64-template") {
		if d["id"] == v2["id"] {
			a.restoredTo(admin, d, "v2\n")
		}
	}
	a.ludus.FinishBuild("box-x64-template")
	a.launch(admin, map[string]any{"blueprintId": other})
}

// A Candidate on a template version older than one installed since, after a failed replacement deleted that one, is
// told before Approval that it cannot launch and how the copy comes back, never that its Ranges run an installed
// version; Approved, it launches once the removed version is restored.
func TestACandidateIsToldWhenNoCopyOfItsTemplateIsInstalled(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeTemplate("box", "box-x64-template", map[string]string{"http/preseed.cfg": "v1\n"})
	a.writeBlueprint("boxed", "box-x64-template")
	if r := a.submit(admin, "boxed"); r.status != 200 { // v1 stays a Candidate
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	v2 := a.boxedElsewhere(admin, "second", "v2\n")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	a.ludus.FinishBuild("box-x64-template")
	v3 := a.boxedElsewhere(admin, "third", "v3\n")
	a.failedReplacement(admin, v3) // deletes v2, then fails
	first := a.blueprintVersions(admin, "boxed")[0]
	w := strings.Join(toStrings(first["warnings"]), " ")
	if strings.Contains(w, "run the installed version") || !strings.Contains(w, "cannot launch") || !strings.Contains(w, "Restore on Ludus") {
		t.Fatalf("Candidate warnings: %s", w)
	}
	if r := a.approveBlueprint(admin, first["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": first["id"]}, "Cookie", admin); r.status != 409 {
		t.Fatalf("launch with no copy on Ludus: %d %v", r.status, r.body)
	}
	a.restoredTo(admin, a.dependencyRows(admin, "template", "box-x64-template")[1], "v2\n")
	a.ludus.FinishBuild("box-x64-template")
	a.launch(admin, map[string]any{"blueprintId": first["id"]})
}

// A Build again held at Ludus keeps the name's install lock: an install of another version waits for it, so the build
// never lands on a version installed meanwhile.
func TestABuildAgainHoldsTheNameUntilLudusAnswers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	a.ludus.FailOnce("POST", "/api/v2/templates", "")
	if r := a.install(admin, v1["id"]); r.status < 500 {
		t.Fatalf("install v1 while the build is refused: %d %v", r.status, r.body)
	}
	v2 := a.boxedNext(admin, "v2\n")
	before := len(a.ludus.Calls())
	reached, release := a.ludus.HoldRequest("POST", "/api/v2/templates")
	defer release()
	first, second := make(chan resp, 1), make(chan resp, 1)
	r1, r2 := reviewedBody(a.row(admin, v1["id"])), reviewedBody(a.row(admin, v2["id"]))
	go func() {
		first <- a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), r1, "Cookie", admin)
	}()
	a.awaitHold(reached, first)
	go func() {
		second <- a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), r2, "Cookie", admin)
	}()
	a.waitForClaimWaiter("dependency template box-x64-template")
	release()
	if r := <-first; r.status != 204 {
		t.Fatalf("build v1 again: %d %v", r.status, r.body)
	}
	if r := <-second; r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	got := changes(a.ludus.Calls()[before:])
	build := slices.Index(got, "POST /templates")
	remove := slices.IndexFunc(got, func(c string) bool { return strings.HasPrefix(c, "DELETE") })
	if build < 0 || remove < 0 || build > remove {
		t.Fatalf("v1's build did not finish before v2 replaced it: %v", got)
	}
}

// A copy found on Ludus has a name Guildhall installed a folder version of, and which version Ludus holds is not known,
// as after a kill during an install: the copy is history with
// nothing installed, never built again, and the only replaced folder version is the uncertain copy an Admin confirms, or
// installs when Ludus holds none. No Restore is offered, as nothing proves Ludus deleted a copy.
func TestALudusCopyIsHistoryWhileTheInstalledVersionIsUnsure(t *testing.T) {
	t.Parallel()
	for _, present := range []bool{true, false} {
		t.Run(fmt.Sprint("present=", present), func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			v1 := a.boxedV1(admin)
			if r := a.install(admin, v1["id"]); r.status != 204 {
				t.Fatalf("install v1: %d %v", r.status, r.body)
			}
			a.ludus.FinishBuild("box-x64-template")
			other, seen := a.approvedOnLudusCopy(admin, "other")
			a.sql("UPDATE dependencies SET status = 'replaced', installed_at = NULL, installed_unsure = true WHERE id = $1", v1["id"])
			if !present {
				a.ludus.RemoveTemplate("box-x64-template")
			}
			a.refusedEvenBare(admin, a.row(admin, seen["id"]))
			if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": other}, "Cookie", admin); r.status != 409 {
				t.Fatalf("launch with no copy Guildhall knows: %d %v", r.status, r.body)
			}
			if d := a.row(admin, v1["id"]); d["restores"] != false || d["unsure"] != true || d["historical"] != false {
				t.Fatalf("v1: %v", d)
			}
			// The way back is Install on Ludus, whether Ludus holds the template or not; it asks for a confirmation
			// only when Ludus holds one.
			w := strings.Join(toStrings(a.blueprintVersions(admin, "other")[0]["warnings"]), " ")
			if !strings.Contains(w, "with Install on Ludus") || strings.Contains(w, "confirms that the template Ludus holds") {
				t.Fatalf("other's warnings: %s", w)
			}
			before := len(a.ludus.Calls())
			body := map[string]any{"adopt": present}
			if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), body, "Cookie", admin); r.status != 204 {
				t.Fatalf("confirm or install v1: %d %v", r.status, r.body)
			}
			if got := changes(a.ludus.Calls()[before:]); present && len(got) != 0 {
				t.Fatalf("confirming the copy changed Ludus: %v", got)
			}
			a.ludus.FinishBuild("box-x64-template")
			a.launch(admin, map[string]any{"blueprintId": other})
		})
	}
}

// With two folder versions replaced and nothing kept of which one Ludus held, both stay history, neither is uncertain or restores, and only a
// new version brings the name back.
func TestSeveralReplacedArchivesAreNeverTrusted(t *testing.T) {
	t.Parallel()
	for _, present := range []bool{true, false} {
		t.Run(fmt.Sprint("present=", present), func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			v1 := a.boxedV1(admin)
			if r := a.install(admin, v1["id"]); r.status != 204 {
				t.Fatalf("install v1: %d %v", r.status, r.body)
			}
			a.ludus.FinishBuild("box-x64-template")
			v2 := a.boxedNext(admin, "v2\n")
			if r := a.install(admin, v2["id"]); r.status != 204 {
				t.Fatalf("install v2: %d %v", r.status, r.body)
			}
			a.ludus.FinishBuild("box-x64-template")
			other, seen := a.approvedOnLudusCopy(admin, "other")
			a.sql("UPDATE dependencies SET status = 'replaced', installed_at = NULL, removed_at = NULL WHERE id IN ($1, $2)", v1["id"], v2["id"])
			if !present {
				a.ludus.RemoveTemplate("box-x64-template")
			}
			for _, id := range []any{seen["id"], v1["id"], v2["id"]} {
				d := a.row(admin, id)
				if d["unsure"] != false || d["restores"] != false {
					t.Fatalf("version %v: %v", id, d)
				}
				a.refusedEvenBare(admin, d)
			}
			if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": other}, "Cookie", admin); r.status != 409 {
				t.Fatalf("launch with no copy Guildhall knows: %d %v", r.status, r.body)
			}
			if w := strings.Join(toStrings(a.blueprintVersions(admin, "other")[0]["warnings"]), " "); !strings.Contains(w, "publishes a release with a changed version of it") {
				t.Fatalf("other's warnings: %s", w)
			}
		})
	}
}

// A Candidate on a copy found on Ludus, of a name Guildhall installed a folder version of, is history from Submit: its
// review says the Blueprint cannot launch until Restore once a failed replacement deleted the installed version.
func TestACandidateOnALudusCopyOfAnInstalledNameIsHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	other, seen := a.submittedOnLudusCopy(admin, "other")
	if d := a.row(admin, seen["id"]); d["installed"] != false || d["historical"] != true {
		t.Fatalf("the Candidate's copy: %v", d)
	}
	v2 := a.boxedNext(admin, "v2\n")
	a.failedReplacement(admin, v2) // deletes v1, then fails
	fresh := a.blueprintVersions(admin, "other")[0]
	if w := strings.Join(toStrings(fresh["warnings"]), " "); !strings.Contains(w, "cannot launch") || !strings.Contains(w, "Restore on Ludus") {
		t.Fatalf("fresh warnings: %s", w)
	}
	if got := fmt.Sprint(fresh["unverified"]); !strings.Contains(got, "history") {
		t.Fatalf("fresh unverified: %s", got)
	}
	if r := a.approveBlueprint(admin, other, "E"); r.status != 200 {
		t.Fatalf("approve on a fresh review: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": other}, "Cookie", admin); r.status != 409 {
		t.Fatalf("launch with no copy on Ludus: %d %v", r.status, r.body)
	}
	a.restoredTo(admin, a.row(admin, v1["id"]), "v1\n")
	a.ludus.FinishBuild("box-x64-template")
	a.launch(admin, map[string]any{"blueprintId": other})
}

// An install holds the name from its upload until Ludus took its build, so another version never lands in between and
// is built in its place: it waits, then replaces the copy.
func TestAnUploadIsBuiltBeforeAnotherVersionTakesItsName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedCode(admin) // let in, not installed yet, as v2
	v2 := a.boxedNext(admin, "v2\n")
	before := len(a.ludus.Calls())
	reached, release := a.ludus.HoldRequest("PUT", "/api/v2/templates")
	defer release()
	first, second := make(chan resp, 1), make(chan resp, 1)
	go func() { first <- a.install(admin, v1["id"]) }()
	a.awaitHold(reached, first)
	go func() { second <- a.install(admin, v2["id"]) }()
	a.waitForClaimWaiter("dependency template box-x64-template")
	release()
	if r := <-first; r.status != 204 {
		t.Fatalf("install v1: %d %v", r.status, r.body)
	}
	if r := <-second; r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	got := changes(a.ludus.Calls()[before:])
	got = slices.DeleteFunc(got, func(c string) bool { return strings.HasPrefix(c, "DELETE") })
	if !slices.Equal(got, []string{"PUT /templates", "POST /templates", "PUT /templates", "POST /templates"}) {
		t.Fatalf("an upload was not built before the next: %v", got)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed: %v", got)
	}
}

// A folder template whose packer file sits in a subfolder installs, replaces and restores: Ludus deletes only the
// packer file's folder, so each upload goes under a fresh top folder and the one left behind never blocks the next.
func TestANestedPackerTemplateIsReplacedAndRestored(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeTemplate("box", "box-x64-template", map[string]string{"packer/http/preseed.cfg": "v1\n"})
	dir := filepath.Join(a.content, "templates", "box")
	if err := os.Rename(filepath.Join(dir, "box.pkr.hcl"), filepath.Join(dir, "packer", "box.pkr.hcl")); err != nil {
		t.Fatal(err)
	}
	a.writeBlueprint("boxed", "box-x64-template")
	a.publishBuilt(admin, a.must(200, a.submit(admin, "boxed"))["id"], "box-x64-template")
	next := func(content string) map[string]any {
		a.editContent(map[string]func(string) string{"templates/box/packer/http/preseed.cfg": func(string) string { return content }})
		if r := a.submit(admin, "boxed"); r.status != 200 {
			t.Fatalf("submit: %d %v", r.status, r.body)
		}
		rows := a.dependencyRows(admin, "template", "box-x64-template")
		d := rows[len(rows)-1]
		if r := a.approveDependency(admin, d["id"]); r.status != 204 {
			t.Fatalf("approve the template version: %d %v", r.status, r.body)
		}
		return a.row(admin, d["id"])
	}
	last := func() string { in := a.ludus.Installs(); return in[len(in)-1].Files["packer/http/preseed.cfg"] }
	v1 := a.dependencyRows(admin, "template", "box-x64-template")[0]
	if last() != "v1\n" || v1["installed"] != true {
		t.Fatalf("v1 after the approval: %v, uploaded %q", v1, last())
	}
	v2 := next("v2\n")
	if r := a.install(admin, v2["id"]); r.status != 204 || last() != "v2\n" {
		t.Fatalf("replace v1 with v2: %d %v, uploaded %q", r.status, r.body, last())
	}
	a.ludus.FinishBuild("box-x64-template")
	v3 := next("v3\n")
	a.failedReplacement(admin, v3) // deletes v2, then the upload fails
	v2 = a.row(admin, v2["id"])
	if v2["restores"] != true {
		t.Fatalf("v2 after the failed replacement: %v", v2)
	}
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(v2), "Cookie", admin); r.status != 204 || last() != "v2\n" {
		t.Fatalf("restore v2: %d %v, uploaded %q", r.status, r.body, last())
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed after the restore: %v", got)
	}
}

// boxHCL is a folder template's packer file with the plain default box-x64-template and source as its source block.
func boxHCL(source string) string {
	return "variable \"vm_name\" {\n  type    = string\n  default = \"box-x64-template\"\n}\n\n" + source + "\n\nbuild {\n  sources = [\"source.proxmox-iso.vm\"]\n}\n"
}

// boxArchive is a stored template archive of box-x64-template as Submit makes it, with packer file hcl.
func boxArchive(t *testing.T, hcl, preseed string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{
		{"source.yml", "manifest_version: 1\nname: guildhall-box-x64-template\n"},
		{"templates/box-x64-template/box.pkr.hcl", hcl},
		{"templates/box-x64-template/http/preseed.cfg", preseed},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A template name Ludus would compute from an expression Guildhall does not read is refused at Submit, and a stored
// version holding one is refused at Install before Ludus changes, however the source block is laid out: the
// installed version stays and no other name arrives.
func TestAComputedTemplateNameIsRefusedBeforeAnyDelete(t *testing.T) {
	t.Parallel()
	for name, source := range map[string]string{
		"multi-line": "source \"proxmox-iso\" \"vm\" {\n  vm_name = \"${var.vm_name}-updated\"\n  http_directory = \"http\"\n}",
		"one-line":   "source \"proxmox-iso\" \"vm\" { vm_name = \"${var.vm_name}-updated\" }",
		"local":      "locals {\n  n = \"box-x64-template-updated\"\n}\n\nsource \"proxmox-iso\" \"vm\" {\n  vm_name = local.n\n}",
	} {
		t.Run(name, func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			v1 := a.boxedV1(admin)
			if r := a.install(admin, v1["id"]); r.status != 204 {
				t.Fatalf("install v1: %d %v", r.status, r.body)
			}
			a.ludus.FinishBuild("box-x64-template")
			hcl := filepath.Join(a.content, "templates", "box", "box.pkr.hcl")
			plain, _ := os.ReadFile(hcl)
			checkFixture(t, os.WriteFile(hcl, []byte(boxHCL(source)), 0o644))
			if r := a.submit(admin, "boxed"); r.status == 200 || !strings.Contains(fmt.Sprint(r.body), "vm_name") {
				t.Fatalf("submit with a computed name: %d %v", r.status, r.body)
			}
			// A version stored before Guildhall refused such a name.
			checkFixture(t, os.WriteFile(hcl, plain, 0o644))
			v2 := a.boxedNext(admin, "v2\n")
			a.sql("UPDATE dependency_archives SET archive = $1 WHERE dependency_id = $2", boxArchive(t, boxHCL(source), "v2\n"), v2["id"])
			before := len(a.ludus.Calls())
			if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(a.row(admin, v2["id"])), "Cookie", admin); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "vm_name") {
				t.Fatalf("install of a stored computed name: %d %v", r.status, r.body)
			}
			if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
				t.Fatalf("Ludus calls: %v", got)
			}
			if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v1["id"]}) {
				t.Fatalf("installed: %v", got)
			}
			if _, ok := a.ludus.TemplateState("box-x64-template-updated"); ok {
				t.Fatal("Ludus got the computed name")
			}
		})
	}
}

// A stored copy that names the template by a direct reference to the variable's plain default, with a comment or as
// a template of that reference alone, gives Ludus the same name: it restores after a failed replacement,
// and Ludus gets the file as stored.
func TestAStoredReferenceToTheDefaultRestores(t *testing.T) {
	t.Parallel()
	for name, source := range map[string]string{
		"comment":       "source \"proxmox-iso\" \"vm\" {\n  vm_name = var.vm_name # use the standard name\n  http_directory = \"http\"\n}",
		"interpolation": "source \"proxmox-iso\" \"vm\" {\n  vm_name = \"${var.vm_name}\"\n  http_directory = \"http\"\n}",
	} {
		t.Run(name, func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			v1 := a.boxedV1(admin)
			stored := boxHCL(source)
			a.sql("UPDATE dependency_archives SET archive = $1 WHERE dependency_id = $2", boxArchive(t, stored, "v1\n"), v1["id"])
			if r := a.install(admin, v1["id"]); r.status != 204 {
				t.Fatalf("install v1: %d %v", r.status, r.body)
			}
			a.ludus.FinishBuild("box-x64-template")
			v2 := a.boxedNext(admin, "v2\n")
			a.failedReplacement(admin, v2)
			rows := a.dependencyRows(admin, "template", "box-x64-template")
			if rows[0]["restores"] != true {
				t.Fatalf("v1: %v", rows[0])
			}
			a.restoredTo(admin, rows[0], "v1\n")
			in := a.ludus.Installs()
			if got := in[len(in)-1].Files["box.pkr.hcl"]; got != stored {
				t.Fatalf("Ludus got %q, want the stored file %q", got, stored)
			}
		})
	}
}
