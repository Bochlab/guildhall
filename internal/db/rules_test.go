package db

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// queries are the statements of queries.sql.go by name, as they run.
func queries(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile("queries.sql.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for i, q := range strings.Split(string(b), "`") {
		if name, ok := strings.CutPrefix(q, "-- name: "); ok && i%2 == 1 {
			name, _, _ = strings.Cut(name, " ")
			out[name] = q
		}
	}
	if len(out) < 290 {
		t.Fatalf("read only %d queries", len(out))
	}
	return out
}

// A read goes to the connections for reading and a write to the one for writing, however the query is laid out.
func TestEachQueryGoesWhereItBelongs(t *testing.T) {
	writes := regexp.MustCompile(`\b(INSERT INTO \w+|UPDATE \w+ (AS \w+ )?SET|DELETE FROM \w+)`)
	all := queries(t)
	all["a line break after the first word"] = "-- name: X :many\n-- Says why.\nSELECT\n    1"
	for name, q := range all {
		if isRead(q) == writes.MatchString(statement(q)) {
			t.Errorf("%s: read is %v", name, isRead(q))
		}
	}
}

// Every write on a table that access depends on either ends what lost access opened, or is known to take none away.
func TestEveryWriteThatCanEndAccessIsMatched(t *testing.T) {
	writes := regexp.MustCompile(`\b(INSERT INTO|UPDATE|DELETE FROM) (people|classes|class_people|assignments|assignment_people|assignment_classes|campaign_courses|course_settings|exam_takes|courses|simulations|simulation_seats|simulation_staff|class_instructors|work_role_trainers)\b`)
	harmless := map[string]string{
		"ScheduleSimulation": "not yet live", "AddSeat": "no range yet", "BindSeat": "gives access", "SeatProblem": "explanation only",
		"SeatRetry":           "removal status only",
		"NameSimulationStaff": "gives", "AddClassInstructor": "gives", "AddTrainer": "gives",
		"ReleaseSimulationFeedback": "feedback on an ended run only",
		"CreatePerson":              "someone new", "InvitePerson": "the invite only", "CreateOIDCPerson": "someone new", "AddLMSPerson": "someone new",
		"forgetUsers": "the Ludus user only", "clearUser": "the Ludus user only", "SetLudusUserMarker": "the Ludus user only", "MarkLudusUserAttempt": "the Ludus user only",
		"SetLudusUserID": "the Ludus user only", "LinkLudusUser": "the Ludus user only",
		"AcceptInvite": "the sign-in only", "SetPassword": "the sign-in only", "SetResetLink": "the sign-in only", "ResetPassword": "the sign-in only", "OIDCSignIn": "the sign-in only", "SetSSOLink": "the sign-in only",
		"SetAvatar": "a picture", "SetName": "a name", "KeepPerson": "gives back", "RemovePerson": "their launches go too",
		"CreateClass": "gives none yet", "AddClassPerson": "gives", "RenameClass": "a name, and whose Owners choose its learners", "EraseFromCourses": "a name", "EraseFromExams": "a name", "CreateAssignment": "gives", "CreateCampaign": "gives",
		"AddAssignmentPeople": "gives", "AddAssignmentClasses": "gives", "AddCampaignCourse": "gives",
		"InsertCourse": "a Candidate, which nobody plays", "DropCourse": "a Candidate, which nobody plays", "ApproveCourse": "gives",
		"RetireCourse": "who started it goes on", "BringBackCourse": "gives back", "ReplaceLiveCourse": "who started it goes on", "DeleteProjectCourses": "refused while anyone used it",
		"SetCourseScoreboard": "the scoreboard only", "TakeExam": "begins one", "SignOffExam": "the result only", "KeepStaffSittings": "a note for the signer", "ApproveSeat": "a word on a part that is over",
	}
	all := queries(t)
	// Sharing a review cannot change the participant, equipment or grants.
	feedback := strings.Join(strings.Fields(statement(all["ReleaseSimulationFeedback"])), " ")
	if !strings.HasPrefix(feedback, "UPDATE simulation_seats SET feedback = $1, reviewed_at=CAST($2 AS timestamptz) WHERE ") || !strings.Contains(feedback, "s.state='ended' AND NOT s.cancelled") {
		t.Error("check that feedback only changes a review after End")
	}
	// Retry notices may update only the cleanup metadata of the bound Range.
	const retry = "UPDATE simulation_seats SET retry_at = $1, removal_stalled = $2 WHERE range_id = CAST($3 AS bigint)"
	if strings.Join(strings.Fields(statement(all["SeatRetry"])), " ") != retry {
		t.Error("check that SeatRetry still changes only the removal status of the bound Range")
	}
	for name, q := range all {
		if q = statement(q); !writes.MatchString(q) {
			continue
		}
		if ends, listed := accessEnds.MatchString(q), harmless[name] != ""; ends == listed {
			t.Errorf("%s: accessEnds matches it: %v; listed as harmless: %v", name, ends, listed)
		}
	}
	for name := range harmless {
		if all[name] == "" {
			t.Errorf("no query is named %s", name)
		}
	}
	files, _ := filepath.Glob("../*/*.go")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := writes.FindString(string(b)); m != "" && !strings.HasSuffix(f, "_test.go") && !strings.HasSuffix(f, "queries.sql.go") && !strings.HasSuffix(f, "db/grants.go") {
			t.Errorf("%s: %q belongs in queries.sql", f, m)
		}
	}
}

// What Go stamps, Go's clock judges: the clock of a Postgres on another host may differ from it.
func TestNoQueryComparesWithTheDatabasesClock(t *testing.T) {
	compares := regexp.MustCompile(`[<>]=?\s*now\(\)|now\(\)\s*([-+<>]|BETWEEN)|BETWEEN\s+now\(\)`)
	for name, q := range queries(t) {
		if m := compares.FindString(q); m != "" {
			t.Errorf("%s has %q: pass the time in", name, m)
		}
	}
}

// A release never changes once made, nor a revision: its files, its package, the Range design it launches and what that
// installs. A version's package and files never change once stored: what people were graded on stays what it was. No trigger
// guards that, so nothing in Guildhall may hold a statement that does it. Erasing a person changes who made a revision, and
// nothing else of it.
func TestNothingChangesFrozenContent(t *testing.T) {
	const rows = `course_packages|course_files|course_designs|project_files|revision_files|dependency_archives|blueprint_dependencies`
	const frozen = `course_packages|course_files|course_designs|project_files|revisions|revision_files|dependency_archives|blueprint_dependencies`
	changes := regexp.MustCompile(`(?i)\bUPDATE\s+(` + rows + `)\b|\bINTO\s+(` + frozen + `)\b[^;\x60]*\bDO\s+UPDATE\b|` +
		`\bUPDATE\s+revisions\s+(AS\s+\w+\s+)?SET\b[^;\x60]*\b(project_id|number|person|note|commit_id|linked_by|title|left_out|by_key|created_at)\s*=[^;\x60]*\bWHERE\b|` +
		`\bUPDATE\s+releases\s+SET\b[^;\x60]*\b(project_id|revision|course_id|blueprint_id|number|digest)\s*=[^;\x60]*\bWHERE\b|` +
		`\bUPDATE\s+(courses|blueprints)\s+SET\b[^;\x60]*\b(slug|digest|version|units|style|range_config|requirements|workstation)\s*=[^;\x60]*\bWHERE\b`)
	var files []string
	for _, glob := range []string{"queries.sql", "schema/*.sql", "../*/*.go", "../../cmd/*/*.go"} {
		m, _ := filepath.Glob(glob)
		files = append(files, m...)
	}
	if !slices.Contains(files, "queries.sql") || !slices.Contains(files, "../catalog/course.go") {
		t.Fatalf("read only %v", files)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := changes.FindString(string(b)); m != "" && !strings.HasSuffix(f, "_test.go") {
			t.Errorf("%s: %q", f, m)
		}
	}
}
