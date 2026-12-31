package server_test

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/Bochlab/guildhall/internal/server"
)

// Programs come first (docs/dev/architecture.md): what a person can do here, a program can do through the API, and an
// agent through MCP. So each route is in docs/api.md, or in this list with the reason why no program uses it. A new
// route belongs in docs/api.md and on a key's list unless one of the first reasons is true of it. Nothing is added to
// "not offered yet": that part only gets shorter.
var noPrograms = map[string][]string{
	"signs somebody in or out, or is about the login itself": {
		"GET /api/setup",
		"POST /api/setup",
		"POST /api/login",
		"POST /api/logout",
		"POST /api/sessions/revoke",
		"GET /api/oidc/login",
		"GET /api/oidc/callback",
		"POST /api/view-as",
		"POST /api/me/password",
		"POST /api/me/ludus-key",
		"POST /api/invite/accept",
		"POST /api/reset/accept",
		"GET /api/me/keys",
		"POST /api/me/keys",
		"POST /api/me/keys/{id}/delete",
		"POST /api/launched/look",
		"POST /api/launched",
		"GET /api/launched",
		"POST /api/launched/leave",
	},
	"a person decides it: who has power, who comes in, who is erased, and what is approved, signed or published": {
		"POST /api/org/{id}/invites",
		"POST /api/work-roles/{id}/trainers",
		"POST /api/work-roles/{id}/people/{person}/{decision}",
		"POST /api/organizations",
		"POST /api/organizations/{id}",
		"POST /api/organizations/{id}/owners",
		"POST /api/people/{id}/name",
		"POST /api/invites",
		"POST /api/invites/{id}/delete",
		"POST /api/people/{id}",
		"POST /api/people/{id}/ludus-user",
		"POST /api/people/{id}/sso-link",
		"POST /api/people/{id}/reset-link",
		"POST /api/people/{id}/delete-ludus-user",
		"POST /api/people/{id}/delete",
		"POST /api/people/{id}/erase",
		"POST /api/classes/{id}/instructors",
		"POST /api/ludus/library/templates/review",
		"POST /api/ludus/library/templates/approve",
		"POST /api/ludus/galaxy/review",
		"POST /api/ludus/galaxy/install",
		"POST /api/ludus",
		"POST /api/ludus/look",
		"POST /api/ludus/trust",
		"POST /api/ludus/endpoint",
		"POST /api/forge/paths/publish",
		"POST /api/forge/paths/hide",
		"POST /api/forge/ready",
		"POST /api/forge/ready/courses",
		"POST /api/forge/ready/templates",
		"POST /api/forge/projects/{id}/clear",
		"POST /api/forge/projects/{id}/delete",
		"POST /api/forge/releases/{id}/review/{step}",
		"POST /api/forge/sources",
		"POST /api/forge/sources/{id}/pull",
		"POST /api/forge/sources/{id}/unlink",
		"POST /api/courses/{id}/retire",
		"POST /api/courses/{id}/bring-back",
		"POST /api/courses/{id}/move",
		"POST /api/courses/{id}/visibility",
		"POST /api/reviews/{id}/{person}",
		"POST /api/blueprints/{id}/retire",
		"POST /api/blueprints/{id}/bring-back",
		"POST /api/blueprints/{id}/visibility",
		"POST /api/dependencies/{id}/install",
		"POST /api/settings",
		"POST /api/settings/records/readers",
		"POST /api/settings/records/readers/{id}/delete",
		"POST /api/settings/records/copy",
		"POST /api/lms",
		"POST /api/lms/{id}/delete",
		"POST /api/lms/launches/{id}/send",
	},
	"a learner does it: a program that did would do the learning or the asking for them": {
		"POST /api/learn/simulations/{id}/submit",
		"POST /api/learn/simulations/{id}/help",
		"GET /api/learn/simulations/{id}",
		"GET /api/learn/simulations",
		"GET /api/learn/roles",
		"POST /api/learn/roles/{id}/{step}",
		"POST /api/learn/courses/{slug}/start",
		"POST /api/me/name",
		"POST /api/forge/projects/{id}/preview",
		"GET /api/previews/{id}",
		"POST /api/previews/{id}/end",
		"GET /api/previews/{id}/files/{path...}",
		"POST /api/previews/{id}/aus/{index}/launch",
		"POST /api/previews/{id}/launches/{n}/{action}",
		"GET /api/previews/{id}/launches/{n}/files/{path...}",
		"POST /api/learn/courses/{slug}/units/{key}/launch",
		"POST /api/learn/courses/{slug}/aus/{index}/launch",
		"POST /api/learn/courses/{slug}/units/{key}/hint",
		"POST /api/learn/courses/{slug}/units/{key}/report",
		"GET /api/learn/launches/{id}",
		"POST /api/learn/launches/{id}/start",
		"POST /api/learn/launches/{id}/responses",
		"POST /api/learn/launches/{id}/state",
		"POST /api/learn/launches/{id}/complete",
		"POST /api/learn/launches/{id}/close",
		"POST /api/learn/launches/{id}/submit",
		"GET /api/learn/launches/{id}/files/{path...}",
		"POST /api/me/avatar",
	},
	"is a stream, a picture, a console or what one page of the app is drawn from": {
		"GET /api/status",
		"GET /api/waiting",
		"GET /api/events",
		"GET /api/forge/scenarios/choices",
		"GET /api/teach/choices",
		"GET /api/teach/simulations/page",
		"GET /api/teach/simulations/{id}/guide",
		"GET /api/work-roles/{id}/choices",
		"GET /api/home",
		"GET /api/learn/history/page",
		"GET /api/courses/{id}/guide",
		"POST /api/courses/{id}/guide",
		"GET /api/names",
		"GET /api/people/page",
		"GET /api/people/{id}/impact",
		"GET /api/ludus/library/offers",
		"GET /api/forge/templates",
		"GET /api/forge/config-schema",
		"GET /api/forge/ready/{slug}/banner",
		"GET /api/courses/page",
		"GET /api/courses/{id}/files",
		"GET /api/courses/{id}/files/{path...}",
		"GET /api/courses/{id}/reach",
		"GET /api/assignments/page",
		"GET /api/assignments/{id}/impact",
		"GET /api/blueprints/page",
		"GET /api/blueprints/{id}/banner",
		"GET /api/dependencies/{id}/files",
		"/xapi/{resource...}",
		"GET /api/ranges/page",
		"GET /api/ranges/{id}/topology",
		"GET /api/ranges/{id}/rdp",
		"GET /api/ranges/{id}/wireguard",
		"POST /api/ranges/{id}/console",
		"GET /api/ranges/{id}/console/view",
		"POST /api/ranges/{id}/desktop",
		"GET /api/ranges/{id}/desktop/view",
		"/api/",
	},
	notYet: {
		"GET /api/health",
		"POST /api/health/{action}",
		"GET /api/forge/scenarios",
		"POST /api/forge/scenarios",
		"GET /api/teach/scenarios",
		"POST /api/teach/simulations/{id}/ranges/{range}/retry",
		"POST /api/teach/simulations/{id}/ranges/{range}/clear",
		"GET /api/teach/simulations/{id}/ranges/{range}",
		"GET /api/teach/simulations/{id}",
		"GET /api/teach/simulations",
		"POST /api/teach/simulations",
		"POST /api/teach/simulations/{id}/help",
		"POST /api/teach/simulations/{id}/deploy",
		"POST /api/teach/simulations/{id}/launch",
		"POST /api/teach/simulations/{id}/end",
		"POST /api/teach/simulations/{id}/reschedule",
		"POST /api/teach/simulations/{id}/cancel",
		"GET /api/organizations",
		"GET /api/teaching/active",
		"GET /api/people",
		"GET /api/people/{id}",
		"GET /api/classes",
		"POST /api/classes",
		"POST /api/classes/{id}",
		"POST /api/classes/{id}/people",
		"POST /api/classes/{id}/learners",
		"POST /api/classes/{id}/delete",
		"GET /api/ludus",
		"GET /api/ludus/library",
		"GET /api/ludus/galaxy",
		"GET /api/forge/paths",
		"GET /api/forge/paths/courses",
		"POST /api/forge/paths",
		"GET /api/forge/ready",
		"GET /api/forge/projects/{id}/answers",
		"GET /api/forge/projects/{id}/reports",
		"POST /api/forge/projects/{id}/reports/{report}/close",
		"POST /api/forge/projects/{id}/comments/{comment}",
		"GET /api/courses",
		"GET /api/courses/{id}/package",
		"GET /api/courses/{id}/package/{which}",
		"POST /api/courses/{id}/scoreboard",
		"GET /api/courses/{id}/trainees",
		"GET /api/courses/{id}/trainees/{person}",
		"GET /api/courses/{id}/trainees/{person}/timeline",
		"GET /api/courses/{id}/report",
		"GET /api/courses/{id}/misses",
		"GET /api/learn/courses",
		"GET /api/learn/courses/{slug}",
		"GET /api/learn/courses/{slug}/scoreboards",
		"GET /api/learn/courses/{slug}/outcomes",
		"GET /api/teach",
		"GET /api/assignments/{id}",
		"POST /api/assignments",
		"POST /api/assignments/{id}",
		"POST /api/assignments/{id}/delete",
		"POST /api/assignments/{id}/people/{person}/end",
		"GET /api/reviews",
		"GET /api/reviews/{id}/{person}",
		"GET /api/blueprints",
		"GET /api/designs",
		"GET /api/dependencies",
		"GET /api/settings",
		"GET /api/settings/records",
		"GET /api/courses/{id}/export",
		"GET /api/lms",
		"GET /api/lms/{id}/launches",
		"POST /api/ranges",
		"GET /api/ranges",
		"GET /api/ranges/{id}",
		"GET /api/ranges/{id}/log",
		"POST /api/ranges/{id}/destroy",
		"POST /api/ranges/{id}/extend",
		"POST /api/ranges/{id}/power",
		"POST /api/ranges/{id}/reset",
		"GET /api/outside-ranges",
	},
}

func TestEachRouteIsForProgramsOrSaysWhyNot(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("../../docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	offered := map[string]bool{"/mcp": true}
	for _, m := range regexp.MustCompile("(?m)^`((?:GET|POST) /[^`]*)`$").FindAllStringSubmatch(string(source), -1) {
		offered[m[1]] = true
	}
	why := map[string]string{}
	for reason, list := range noPrograms {
		for _, r := range list {
			if why[r] != "" {
				t.Errorf("%s has two reasons", r)
			}
			why[r] = reason
		}
	}
	routes := server.Routes()
	for _, r := range routes {
		switch {
		case offered[r] && why[r] != "":
			t.Errorf("%s is in docs/api.md: take it off the list %q", r, why[r])
		case !offered[r] && why[r] == "":
			t.Errorf("%s: say in docs/api.md how a program uses it, and open it to an API key and MCP, or give the reason why not here", r)
		}
	}
	for r := range why {
		if !slices.Contains(routes, r) {
			t.Errorf("%s has a reason and is no route", r)
		}
	}
	if n := len(noPrograms[notYet]); n > 76 {
		t.Errorf("%d routes are not offered to programs yet, and there were 76: offer the new ones", n)
	}
}

const notYet = "not offered yet"
