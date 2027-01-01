package audit

import (
	"regexp"
	"strings"
)

// kinds are the kinds of event, by what their actions begin with, each with the words for one and for all of them.
var kinds = [][3]string{
	{"login", "Sign-in", "Sign-ins"}, {"logout", "Sign-out", "Sign-outs"}, {"sessions", "Sign-ins", "Signing everyone out"}, {"setup", "Setup", "Setup"},
	{"person", "Person", "People"}, {"class", "Class", "Classes"}, {"assignment", "Assignment", "Assignments"}, {"exam", "Exam", "Exams"},
	{"organization", "Organization", "Organizations"}, {"role", "Qualification", "Qualifications"}, {"skillbook", "Skillbook", "Skillbooks"},
	{"campaign", "Campaign", "Campaign assessments"},
	{"scenario", "Scenario", "Scenarios"}, {"simulation", "Simulation", "Simulations"},
	{"path", "Path", "Paths"}, {"guide", "Instructor guide", "Instructor guides"},
	{"course", "Course", "Course launches"}, {"forge", "Forge", "The Forge"}, {"key", "API key", "API keys"}, {"catalog", "Content", "Content and what Ludus holds"},
	{"range", "Range", "Ranges destroyed"}, {"ludus", "Ludus", "The Ludus connection"}, {"settings", "Settings", "Settings"}, {"records", "Learning records", "Learning records"},
	{"lms", "Other LMS", "Other LMSs"}, {"health", "Health", "Health"}, {"access", "Access", "Pages refused"}, {"audit", "Audit", "Reads of the audit"},
}

// Kind is what an action begins with.
func Kind(action string) string {
	kind, _, _ := strings.Cut(action, ".")
	return kind
}

func kindOf(kind string) (one, all string) {
	for _, k := range kinds {
		if k[0] == kind {
			return k[1], k[2]
		}
	}
	return kind, kind
}

// KindName is the words for all events of a kind, and whether it has some.
func KindName(kind string) (string, bool) {
	_, all := kindOf(kind)
	return all, all != kind
}

var spelled = map[string]string{"ludus": "Ludus", "sso": "SSO", "oidc": "single sign-on", "id": "ID", "skillbook": "Skillbook"}

// What says what an action did, made from its own name, so that a new one reads well without a list of them.
func What(action string) string {
	kind, rest, _ := strings.Cut(action, ".")
	one, _ := kindOf(kind)
	words := strings.FieldsFunc(rest, func(r rune) bool { return strings.ContainsRune("._- ", r) })
	for i, w := range words {
		if s, ok := spelled[w]; ok {
			words[i] = s
		}
	}
	if len(words) == 0 {
		return one
	}
	return one + ": " + strings.Join(words, " ")
}

// Names are what the numbers in targets and reasons are called now: "class:3" is "SOC 2027". A person is there by their
// email too.
type Names map[string]string

// To says what an event was done to: "person:sam@example.com" as "person Sam Reyes", or nothing where the kind alone says
// no more than what happened.
func (n Names) To(target string) string {
	kind, value, ok := strings.Cut(target, ":")
	if !ok {
		return ""
	}
	if name := n[target]; name != "" {
		value = name
	}
	return strings.ReplaceAll(kind, "_", " ") + " " + value
}

var (
	named = regexp.MustCompile(`^(organization|role|simulation|class):\d+$`)
	plain = regexp.MustCompile(`^[a-z_]+$`)
)

// Why says why, or what about it: an Organization or Class by its name, a word of the server's in plain letters, and else
// as it is kept.
func (n Names) Why(reason string) string {
	if named.MatchString(reason) {
		kind, id, _ := strings.Cut(reason, ":")
		if name := n[reason]; name != "" {
			id = name
		}
		one, _ := kindOf(kind)
		return one + " " + id
	}
	if plain.MatchString(reason) {
		return strings.ReplaceAll(reason, "_", " ")
	}
	return reason
}

// byKey ends the principal of what somebody's API key did.
const byKey = " (API key)"

// Person is who did it without the API key they did it with.
func Person(principal string) string { return strings.TrimSuffix(principal, byKey) }
