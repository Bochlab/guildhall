package audit

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestWhatHappenedInWords(t *testing.T) {
	names := Names{"class:3": "SOC", "person:sam@example.com": "Sam Reyes", "role:1": "Host Analyst"}
	for action, want := range map[string]string{
		"person.delete_ludus_user": "Person: delete Ludus user",
		"login.oidc_refused":       "Sign-in: single sign-on refused",
		"logout":                   "Sign-out",
		"new.thing":                "new: thing",
		"role.open-skillbook":      "Qualification: open Skillbook",
	} {
		if got := What(action); got != want {
			t.Errorf("%s: %q, not %q", action, got, want)
		}
	}
	for target, want := range map[string]string{
		"person:sam@example.com":      "person Sam Reyes",
		"person:lee@example.com":      "person lee@example.com",
		"route:POST /api/people/{id}": "route POST /api/people/{id}",
		"lms_launch:7":                "lms launch 7",
		"role:1":                      "role Host Analyst",
		"settings":                    "",
	} {
		if got := names.To(target); got != want {
			t.Errorf("%s: %q, not %q", target, got, want)
		}
	}
	for reason, want := range map[string]string{
		"class:3": "Class SOC", "class:4": "Class 4", "role:1": "Qualification Host Analyst", "owner_left_queue": "owner left queue",
		"closes none to 2026-12-09, added disk_audit": "closes none to 2026-12-09, added disk_audit",
	} {
		if got := names.Why(reason); got != want {
			t.Errorf("%s: %q, not %q", reason, got, want)
		}
	}
}

func TestEveryActionHasAKindWithWords(t *testing.T) {
	src, err := os.ReadFile("../server/audit.go")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(src), "var allowlist")
	list, _, _ = strings.Cut(list, "var reasons")
	kept := regexp.MustCompile(`"([a-z]+)(?:\.[a-z_-]+)?":\s*\{`).FindAllStringSubmatch(list, -1)
	if len(kept) <= 60 {
		t.Fatalf("%d actions read from the list", len(kept))
	}
	for _, m := range kept {
		if _, ok := KindName(m[1]); !ok {
			t.Errorf("%s has no words", m[1])
		}
	}
}

func TestAWordFindsItsOtherForms(t *testing.T) {
	for word, want := range map[string]string{"certified": "certif", "refused": "refus", "signing": "sign", "classes": "classe", "access": "access",
		"saved": "sav", "used": "used", "sam@example.com": "sam@example.com", "range:40": "range:40", "ring": "ring"} {
		if got := stem(word); got != want {
			t.Errorf("%s: %s, not %s", word, got, want)
		}
	}
}

func TestAMisspelledWordIsTakenForTheClosest(t *testing.T) {
	known := map[string]bool{}
	for _, w := range []string{"olive", "oliver", "hart", "host", "analyst", "skillbook", "certify", "blueprint", "range", "lena", "fischer"} {
		known[w] = true
	}
	for word, want := range map[string][]string{
		"olvie":    {"olive", "oliver"}, // two letters swapped
		"analits":  {"analyst"},
		"skilbok":  {"skillbook"},
		"fisher":   {"fischer"},
		"bluprnt":  {"blueprint"},
		"blewprin": {"blueprint"}, // the beginning of a word is enough
		"hst":      nil,           // too short to guess
		"zebra":    nil,
		"1234567":  nil, // a number is right or not there
	} {
		if got := closest(known, word); mayMiss(word) > 0 && !slices.Equal(got, want) || mayMiss(word) == 0 && want != nil {
			t.Errorf("%s: %v, not %v", word, got, want)
		}
	}
}
