package server_test

import (
	"fmt"
	"regexp"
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
	if regexp.MustCompile(`(?i)internal error|class_people|sql|table`).MatchString(said) {
		t.Fatalf("it says what only the log should: %s", said)
	}
	for _, l := range a.logLines("request failed") {
		if l["code"] == m[1] && l["err"] != "" {
			return
		}
	}
	t.Fatalf("no log line has %s: %v", m[1], a.logLines("request failed"))
}
