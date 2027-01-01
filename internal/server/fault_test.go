package server_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// Whoever meets a fault of Guildhall's own reads what to do about it and a code. The log line with that code says why,
// which the answer never does.
func TestAFaultAnswersWithTheCodeOfItsLogLine(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.sql("ALTER TABLE class_people RENAME TO gone")
	r := a.do("GET", "/api/classes", nil, "Cookie", admin)
	said := fmt.Sprint(r.body["error"])
	m := regexp.MustCompile(`code ([A-Z2-7]{8})\b`).FindStringSubmatch(said)
	if r.status != 500 || m == nil {
		t.Fatalf("%d %s", r.status, said)
	}
	if regexp.MustCompile(`(?i)internal error|class_people|sql|table`).MatchString(strings.Replace(said, m[1], "", 1)) { // the code is random, and one was JT2JSQL7
		t.Fatalf("it says what only the log should: %s", said)
	}
	for _, l := range a.logLines("request failed") {
		if l["code"] == m[1] && l["err"] != "" {
			return
		}
	}
	t.Fatalf("no log line has %s: %v", m[1], a.logLines("request failed"))
}

func TestDiagnosticBoundaries(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	const marker = "SYNTHETIC_PRIVATE_MARKER"
	stop := a.failQuery("ListClasses", marker)
	r := a.do("GET", "/api/classes?detail="+marker, nil, "Cookie", admin, "X-Request-ID", marker, "Referer", marker)
	stop()
	a.must(500, r)
	id := r.header.Get("X-Request-Id")
	if id == "" || id == marker || !strings.Contains(a.logs.String(), id) {
		t.Fatal("missing server request ID")
	}
	a.must(200, a.do("GET", "/api/classes?detail="+marker, nil, "Cookie", admin))
	a.do("GET", "/api/oidc/callback?error="+marker+"&error_description="+marker+"&code="+marker, nil)
	for i, staff := range []bool{false, true} {
		cookie := a.addPersonAs(admin, fmt.Sprintf("reader%d@example.com", i), false, staff)
		for _, path := range []string{"/api/audit", "/api/records/exports", "/api/records/exports/1/file"} {
			a.must(403, a.do("GET", path, nil, "Cookie", cookie))
		}
	}
	audit := a.must(200, a.do("GET", "/api/audit", nil, "Cookie", admin))
	if len(a.logLines("single sign-on refused by the provider")) == 0 {
		t.Fatal("missing refusal event")
	}
	if strings.Contains(a.logs.String()+fmt.Sprint(audit, r.body), marker) {
		t.Fatal("synthetic marker reached diagnostics")
	}
}
