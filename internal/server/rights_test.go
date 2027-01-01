package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/server"
)

// roles are who asks, in the order of a row of rights: nobody signed in, a Learner, an Instructor, an Author, an Admin,
// an Author's API key, a person another LMS launched into one Range Unit, an Owner of an Organization and a trainer of a Work
// Role. The last two are learners elsewhere.
var roles = []string{"nobody", "learner", "instructor", "author", "admin", "key", "launched", "owner", "trainer"}

// rights is who gets past the door of each route: o is in, x is refused (403), - is asked to sign in (401). It is written
// by hand, never made from the code: a row changes only when who may do a thing changes on purpose. What a route then
// refuses by itself, such as another person's Range, has tests of its own. The launched person asks for their own unit.
var rights = map[string]string{
	// Open: signing in, setup, health probes, and what a launch from another LMS asks.
	"GET /api/live":            "o o o o o x x o o",
	"GET /api/ready":           "o o o o o x x o o",
	"GET /api/setup":           "o o o o o x o o o",
	"POST /api/setup":          "o o o o o x x o o",
	"POST /api/login":          "o o o o o x x o o",
	"POST /api/logout":         "o o o o o x o o o",
	"GET /api/oidc/login":      "o o o o o x x o o",
	"GET /api/oidc/callback":   "o o o o o x x o o",
	"POST /api/invite/accept":  "o o o o o x x o o",
	"POST /api/reset/accept":   "o o o o o x x o o",
	"POST /api/launched/look":  "o o o o o x o o o",
	"POST /api/launched":       "o o o o o x o o o",
	"GET /api/launched":        "o o o o o x o o o",
	"POST /api/launched/leave": "o o o o o x o o o",
	"/api/":                    "o o o o o x x o o",
	// An agent's way in, which takes a key and no login.
	"/mcp": "- x x - - o x - -",
	// Another system's own credential, which none of these is.
	"/xapi/{resource...}": "- - - - - x - - -",
	// Learn: everyone signed in.
	"GET /api/me":                                                 "- o o o o o o o o",
	"POST /api/view-as":                                           "- o o o o x x o o",
	"GET /api/status":                                             "- o o o o x x o o",
	"GET /api/forge/scenarios":                                    "- x x o o o x x x",
	"GET /api/forge/scenarios/choices":                            "- x x o o o x x x",
	"POST /api/forge/scenarios":                                   "- x x o o o x x x",
	"GET /api/teach/scenarios":                                    "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/ranges/{range}/retry":       "- x x x o x x x x",
	"POST /api/teach/simulations/{id}/ranges/{range}/clear":       "- x o x o x x x o",
	"GET /api/teach/simulations/{id}/ranges/{range}":              "- x o x o x x x o",
	"GET /api/teach/simulations/{id}/ranges/{range}/watch":        "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/ranges/{range}/desktop":     "- x o x o x x x o",
	"GET /api/teach/simulations/{id}/ranges/{range}/desktop/view": "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/ranges/{range}/console":     "- x o x o x x x o",
	"GET /api/teach/simulations/{id}/ranges/{range}/console/view": "- x o x o x x x o",
	"GET /api/teach/choices":                                      "- x o x o x x x x",
	"POST /api/teach/simulations/{id}/ranges/{range}/destroy":     "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/people":                     "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/approve":                    "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/seat":                       "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/who":                        "- x o x o x x o o",
	"GET /api/teach/runners":                                      "- x o x o x x o o",
	"GET /api/org/simulations":                                    "- x x x o x x o o",
	"GET /api/teach/simulations/page":                             "- x o x o x x x o",
	"GET /api/teach/simulations/{id}":                             "- x o x o x x x o",
	"GET /api/teach/simulations":                                  "- x o x o x x x o",
	"POST /api/teach/simulations":                                 "- x o x o x x x o",
	"GET /api/learn/simulations":                                  "- o o o o x x o o",
	"GET /api/learn/simulations/{id}":                             "- o o o o x x o o",
	"POST /api/learn/simulations/{id}/help":                       "- o o o o x x o o",
	"POST /api/learn/simulations/{id}/submit":                     "- o o o o x x o o",
	"GET /api/teach/simulations/{id}/guide":                       "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/help":                       "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/deploy":                     "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/launch":                     "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/end":                        "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/reschedule":                 "- x o x o x x x o",
	"POST /api/teach/simulations/{id}/cancel":                     "- x o x o x x x o",
	"GET /api/home":                                               "- o o o o x x o o",
	"GET /api/learn/history/page":                                 "- o o o o x x o o",
	"POST /api/learn/courses/{slug}/start":                        "- o o o o x x o o",
	"POST /api/me/password":                                       "- o o o o x x o o",
	"POST /api/me/avatar":                                         "- o o o o x x o o",
	"POST /api/me/keys/{id}/delete":                               "- o o o o x x o o",
	"GET /api/courses/{id}/files/{path...}":                       "- o o o o x o o o",
	"GET /api/learn/courses":                                      "- o o o o x x o o",
	"GET /api/learn/courses/{slug}":                               "- o o o o x o o o",
	"GET /api/learn/courses/{slug}/notebook":                      "- o o o o x x o o",
	"POST /api/learn/courses/{slug}/notebook":                     "- o o o o x x o o",
	"GET /api/learn/courses/{slug}/scoreboards":                   "- o o o o x x o o",
	"POST /api/learn/courses/{slug}/units/{key}/launch":           "- o o o o x o o o",
	"POST /api/learn/courses/{slug}/units/{key}/hint":             "- o o o o x o o o",
	"POST /api/learn/courses/{slug}/units/{key}/report":           "- o o o o x o o o",
	"POST /api/learn/courses/{slug}/aus/{index}/launch":           "- o o o o x o o o",
	"GET /api/learn/campaigns/{id}/portfolio":                     "- o o o o x x o o",
	"POST /api/learn/campaigns/{id}/portfolio":                    "- o o o o x x o o",
	"GET /api/learn/courses/{slug}/outcomes":                      "- o o o o x x o o",
	"GET /api/learn/launches/{id}":                                "- o o o o x o o o",
	"POST /api/learn/launches/{id}/start":                         "- o o o o x o o o",
	"POST /api/learn/launches/{id}/responses":                     "- o o o o x x o o",
	"POST /api/learn/launches/{id}/state":                         "- o o o o x x o o",
	"POST /api/learn/launches/{id}/complete":                      "- o o o o x x o o",
	"POST /api/learn/launches/{id}/close":                         "- o o o o x o o o",
	"POST /api/learn/launches/{id}/submit":                        "- o o o o x o o o",
	"GET /api/learn/launches/{id}/files/{path...}":                "- o o o o x x o o",
	"GET /api/blueprints/{id}/banner":                             "- o o o o x x o o",
	"GET /api/designs":                                            "- o o o o x x o o",
	"POST /api/ranges":                                            "- o o o o x x o o",
	"GET /api/ranges":                                             "- o o o o x x o o",
	"GET /api/events":                                             "- o o o o x o o o",
	"GET /api/waiting":                                            "- x o o o x x o o",
	"GET /api/ranges/{id}":                                        "- o o o o x o o o",
	"GET /api/ranges/{id}/log":                                    "- o o o o x x o o",
	"POST /api/ranges/{id}/destroy":                               "- o o o o x o o o",
	"POST /api/ranges/{id}/extend":                                "- o o o o x o o o",
	"GET /api/ranges/{id}/topology":                               "- o o o o x o o o",
	"POST /api/ranges/{id}/power":                                 "- o o o o x o o o",
	"POST /api/ranges/{id}/reset":                                 "- o o o o x o o o",
	"GET /api/ranges/{id}/rdp":                                    "- o o o o x o o o",
	"GET /api/ranges/{id}/wireguard":                              "- o o o o x o o o",
	"POST /api/ranges/{id}/console":                               "- o o o o x o o o",
	"GET /api/ranges/{id}/console/view":                           "- o o o o x o o o",
	"POST /api/ranges/{id}/desktop":                               "- o o o o x o o o",
	"GET /api/ranges/{id}/desktop/view":                           "- o o o o x o o o",
	"GET /api/ranges/{id}/share":                                  "- o o o o x x o o",
	"GET /api/outside-ranges":                                     "- o o o o x x o o",
	"POST /api/me/name":                                           "- o o o o x x o o",
	"GET /api/names":                                              "- o o o o x x o o",
	"GET /api/learn/roles":                                        "- o o o o x x o o",
	"GET /api/learn/roles/{id}":                                   "- o o o o x x o o",
	"POST /api/learn/roles/{id}/{step}":                           "- o o o o x x o o",
	// Org: Owners, trainers and Admins. A trainer gets their Work Roles and nothing of the Organization.
	"GET /api/org":                                         "- x x x o x x o o",
	"GET /api/org/chart":                                   "- x x x o x x o o",
	"GET /api/org/people/{id}/profile":                     "- x x x o x x o o",
	"GET /api/org/{id}":                                    "- x x x o x x o x",
	"GET /api/org/{id}/people/page":                        "- x x x o x x o x",
	"GET /api/org/{id}/accounts":                           "- x x x o x x o x",
	"POST /api/org/{id}/people":                            "- x x x o x x o x",
	"POST /api/org/{id}/invites":                           "- x x x o x x o x",
	"POST /api/org/{id}/roles":                             "- x x x o x x o x",
	"POST /api/org/{id}/levels":                            "- x x x o x x o x",
	"POST /api/org/{id}/teams":                             "- x x x o x x o x",
	"POST /api/org/{id}":                                   "- x x x o x x o x",
	"GET /api/work-roles/{id}":                             "- x x x o x x o o",
	"POST /api/work-roles/{id}":                            "- x x x o x x o x",
	"GET /api/work-roles/{id}/holders/page":                "- x x x o x x o o",
	"GET /api/work-roles/{id}/choices":                     "- x x x o x x o o",
	"POST /api/work-roles/{id}/trainers":                   "- x x x o x x o o",
	"GET /api/work-roles/{id}/people/{person}":             "- x x x o x x o o",
	"GET /api/work-roles/{id}/people/{person}/way":         "- x x x o x x o o",
	"POST /api/work-roles/{id}/people/{person}/signatures": "- x x x o x x o o",
	"POST /api/work-roles/{id}/people/{person}/signatures/{signature}/withdraw": "- x x x o x x o o",
	"GET /api/org/{id}/examples":                           "- x x x o x x o x",
	"POST /api/org/{id}/examples":                          "- x x x o x x o x",
	"POST /api/org/{id}/examples/remove":                   "- x x x o x x o x",
	"GET /api/org/choices":                                 "- x x x o x x o o",
	"GET /api/org/simulations/{id}/items":                  "- x x x o x x o o",
	"POST /api/work-roles/{id}/pipeline":                   "- x x x o x x o x",
	"GET /api/work-roles/{id}/skillbook":                   "- x x x o x x o o",
	"GET /api/work-roles/{id}/skillbook/{number}":          "- x x x o x x o o",
	"POST /api/work-roles/{id}/skillbook/changes":          "- x x x o x x o o",
	"POST /api/work-roles/{id}/skillbook/{decision}":       "- x x x o x x o o",
	"GET /api/org/{id}/readiness":                          "- x x x o x x o o",
	"GET /api/org/{id}/standings/page":                     "- x x x o x x o x",
	"GET /api/org/{id}/standings/file":                     "- x x x o x x o x",
	"POST /api/org/{id}/targets":                           "- x x x o x x o x",
	"POST /api/work-roles/{id}/people/{person}/{decision}": "- x x x o x x o o",
	// Teach: Instructors and Admins.
	"POST /api/classes/{id}/people":                    "- x o x o x x x x",
	"POST /api/me/ludus-key":                           "- x o x o x x x x",
	"POST /api/invites":                                "- x o x o x x x x",
	"POST /api/invites/{id}/delete":                    "- x o x o x x x x",
	"POST /api/classes":                                "- x o x o x x x x",
	"GET /api/people":                                  "- x o x o x x x x",
	"GET /api/people/page":                             "- x o x o x x x x",
	"GET /api/classes":                                 "- x o x o x x x x",
	"GET /api/classes/{id}/progress":                   "- x o x o x x x x",
	"POST /api/courses/{id}/move":                      "- x o x o x x x x",
	"GET /api/courses/{id}/reach":                      "- x o x o x x x x",
	"POST /api/courses/{id}/scoreboard":                "- x o x o x x x x",
	"GET /api/courses/{id}/trainees":                   "- x o x o x x x x",
	"GET /api/teaching/active":                         "- x o x o x x x x",
	"GET /api/teaching/counts":                         "- x o x o x x x x",
	"GET /api/courses/{id}/guide":                      "- x o x o x x x x",
	"POST /api/courses/{id}/guide":                     "- x o x o x x x x",
	"GET /api/courses/{id}/trainees/{person}":          "- x o x o x x x x",
	"GET /api/courses/{id}/trainees/{person}/timeline": "- x o x o x x x x",
	"GET /api/courses/{id}/misses":                     "- x o x o x x x x",
	"GET /api/courses/{id}/report":                     "- x o x o x x x x",
	"GET /api/teach":                                   "- x o x o x x x x",
	"GET /api/assignments/page":                        "- x o x o x x x x",
	"GET /api/assignments/{id}/rubric":                 "- x o x o x x x x",
	"POST /api/assignments/{id}/rubric":                "- x o x o x x x x",
	"GET /api/assignments/{id}/portfolios/{person}":    "- x o x o x x x x",
	"POST /api/assignments/{id}/portfolios/{person}":   "- x o x o x x x x",
	"GET /api/assignments/{id}":                        "- x o x o x x x x",
	"GET /api/assignments/{id}/impact":                 "- x o x o x x x x",
	"POST /api/assignments":                            "- x o x o x x x x",
	"POST /api/assignments/{id}":                       "- x o x o x x x x",
	"POST /api/assignments/{id}/delete":                "- x o x o x x x x",
	"POST /api/assignments/{id}/people/{person}/end":   "- x o x o x x x x",
	"GET /api/reviews":                                 "- x o x o x x x x",
	"GET /api/reviews/{id}/{person}":                   "- x o x o x x x x",
	"POST /api/reviews/{id}/{person}":                  "- x o x o x x x x",
	"POST /api/blueprints/{id}/retire":                 "- x o x o x x x x",
	"POST /api/blueprints/{id}/bring-back":             "- x o x o x x x x",
	"POST /api/blueprints/{id}/visibility":             "- x o x o x x x x",
	// Instructors, Authors and Admins: every release, to read and download, and nobody's results.
	"GET /api/courses":                      "- x o o o x x x x",
	"GET /api/courses/page":                 "- x o o o x x x x",
	"GET /api/courses/{id}/files":           "- x o o o x x x x",
	"GET /api/courses/{id}/package":         "- x o o o x x x x",
	"GET /api/courses/{id}/package/{which}": "- x o o o x x x x",
	"GET /api/blueprints":                   "- x o o o x x x x",
	"GET /api/blueprints/page":              "- x o o o x x x x",
	"GET /api/courses/{id}/export":          "- x o o o x x x x",
	// The Forge: Authors and Admins. An API key works on drafts, their Check and test runs only.
	"GET /api/me/keys":                                        "- x x o o x x o o",
	"POST /api/me/keys":                                       "- x x o o x x o o",
	"GET /api/forge":                                          "- x x o o o x x x",
	"GET /api/forge/instructions":                             "- x x o o o x x x",
	"GET /api/forge/skills":                                   "- x x o o o x x x",
	"GET /api/forge/skills/{name}":                            "- x x o o o x x x",
	"GET /api/forge/templates":                                "- x x o o x x x x",
	"GET /api/forge/config-schema":                            "- x x o o x x x x",
	"POST /api/forge/projects":                                "- x x o o o x x x",
	"POST /api/forge/archives":                                "- x x o o o x x x",
	"GET /api/forge/ready":                                    "- x x o o x x x x",
	"GET /api/forge/paths":                                    "- x x o o x x x x",
	"GET /api/forge/paths/courses":                            "- x x o o x x x x",
	"POST /api/forge/paths":                                   "- x x o o x x x x",
	"POST /api/forge/paths/publish":                           "- x x x o x x x x",
	"POST /api/forge/paths/hide":                              "- x x x o x x x x",
	"POST /api/forge/ready":                                   "- x x x o x x x x",
	"POST /api/forge/ready/courses":                           "- x x x o x x x x",
	"GET /api/forge/ready/{slug}/banner":                      "- x x x o x x x x",
	"POST /api/forge/ready/templates":                         "- x x x o x x x x",
	"GET /api/forge/projects/{id}":                            "- x x o o o x x x",
	"GET /api/forge/projects/{id}/progress":                   "- x x o o o x x x",
	"GET /api/forge/projects/{id}/revisions":                  "- x x o o o x x x",
	"GET /api/forge/projects/{id}/files/{revision}/{path...}": "- x x o o o x x x",
	"GET /api/forge/projects/{id}/compare":                    "- x x o o o x x x",
	"GET /api/forge/projects/{id}/answers":                    "- x x o o x x x x",
	"POST /api/forge/projects/{id}/comments/{comment}":        "- x x o o x x x x",
	"GET /api/forge/projects/{id}/reports":                    "- x x o o x x x x",
	"POST /api/forge/projects/{id}/reports/{report}/close":    "- x x o o x x x x",
	"POST /api/forge/projects/{id}/save":                      "- x x o o o x x x",
	"POST /api/forge/projects/{id}/restore":                   "- x x o o o x x x",
	"POST /api/forge/projects/{id}/clear":                     "- x x o o x x x x",
	"POST /api/forge/projects/{id}/delete":                    "- x x o o x x x x",
	"POST /api/forge/projects/{id}/preview":                   "- x x o o x x x x",
	"POST /api/forge/projects/{id}/release":                   "- x x o o o x x x",
	"GET /api/forge/releases/{id}":                            "- x x o o o x x x",
	"POST /api/forge/releases/{id}/test":                      "- x x o o o x x x",
	"POST /api/forge/tests/{id}/solved":                       "- x x o o o x x x",
	"POST /api/forge/ranges/{id}/destroy":                     "- x x o o o x x x",
	"POST /api/forge/releases/{id}/review/{step}":             "- x x o o x x x x",
	"POST /api/forge/sources":                                 "- x x o o x x x x",
	"POST /api/forge/sources/{id}/pull":                       "- x x o o x x x x",
	"POST /api/forge/sources/{id}/unlink":                     "- x x o o x x x x",
	"GET /api/previews/{id}":                                  "- x x o o x x x x",
	"POST /api/previews/{id}/end":                             "- x x o o x x x x",
	"GET /api/previews/{id}/files/{path...}":                  "- x x o o x x x x",
	"POST /api/previews/{id}/aus/{index}/launch":              "- x x o o x x x x",
	"POST /api/previews/{id}/launches/{n}/{action}":           "- x x o o x x x x",
	"GET /api/previews/{id}/launches/{n}/files/{path...}":     "- x x o o x x x x",
	// Admin.
	"GET /api/organizations":                         "- x x x o x x x x",
	"POST /api/organizations":                        "- x x x o x x x x",
	"POST /api/organizations/{id}":                   "- x x x o x x x x",
	"POST /api/organizations/{id}/owners":            "- x x x o x x x x",
	"POST /api/people/{id}/name":                     "- x x x o x x x x",
	"GET /api/audit":                                 "- x x x o x x x x",
	"GET /api/audit/overview":                        "- x x x o x x x x",
	"GET /api/health":                                "- x x x o x x x x",
	"POST /api/health/{action}":                      "- x x x o x x x x",
	"POST /api/sessions/revoke":                      "- x x x o x x x x",
	"POST /api/people/{id}":                          "- x x x o x x x x",
	"POST /api/people/{id}/ludus-user":               "- x x x o x x x x",
	"POST /api/people/{id}/sso-link":                 "- x x x o x x x x",
	"POST /api/people/{id}/reset-link":               "- x x x o x x x x",
	"POST /api/people/{id}/delete-ludus-user":        "- x x x o x x x x",
	"POST /api/people/{id}/delete":                   "- x x x o x x x x",
	"GET /api/people/{id}":                           "- x x x o x x x x",
	"GET /api/people/{id}/impact":                    "- x x x o x x x x",
	"GET /api/ranges/page":                           "- x x x o x x x x",
	"POST /api/people/{id}/erase":                    "- x x x o x x x x",
	"GET /api/records/exports":                       "- x x x o x x x x",
	"GET /api/records/exports/{id}/file":             "- x x x o x x x x",
	"POST /api/records/exports":                      "- x x x o x x x x",
	"GET /api/records/exports/{id}":                  "- x x x o x x x x",
	"GET /api/records/actors":                        "- x x x o x x x x",
	"POST /api/classes/{id}":                         "- x x x o x x x x",
	"POST /api/classes/{id}/learners":                "- x o x o x x x x",
	"POST /api/classes/{id}/instructors":             "- x o x o x x x x",
	"POST /api/classes/{id}/delete":                  "- x x x o x x x x",
	"GET /api/ludus":                                 "- x x x o x x x x",
	"GET /api/ludus/sources":                         "- x x x o x x x x",
	"GET /api/ludus/library":                         "- x x x o x x x x",
	"POST /api/ludus/library/templates/review":       "- x x x o x x x x",
	"POST /api/ludus/library/templates/approve":      "- x x x o x x x x",
	"GET /api/ludus/galaxy":                          "- x x x o x x x x",
	"POST /api/ludus/galaxy/review":                  "- x x x o x x x x",
	"POST /api/ludus/galaxy/install":                 "- x x x o x x x x",
	"GET /api/ludus/library/offers":                  "- x x x o x x x x",
	"POST /api/ludus":                                "- x x x o x x x x",
	"POST /api/ludus/look":                           "- x x x o x x x x",
	"POST /api/ludus/trust":                          "- x x x o x x x x",
	"POST /api/ludus/endpoint":                       "- x x x o x x x x",
	"POST /api/courses/{id}/retire":                  "- x x x o x x x x",
	"POST /api/courses/{id}/bring-back":              "- x x x o x x x x",
	"POST /api/courses/{id}/visibility":              "- x x x o x x x x",
	"GET /api/dependencies":                          "- x x x o x x x x",
	"GET /api/dependencies/{id}/files":               "- x x x o x x x x",
	"POST /api/dependencies/{id}/install":            "- x x x o x x x x",
	"GET /api/settings":                              "- x x x o x x x x",
	"POST /api/settings":                             "- x x x o x x x x",
	"POST /api/settings/watchers":                    "- x x x o x x x x",
	"GET /api/settings/records":                      "- x x x o x x x x",
	"POST /api/settings/records/readers":             "- x x x o x x x x",
	"POST /api/settings/records/readers/{id}/delete": "- x x x o x x x x",
	"POST /api/settings/records/copy":                "- x x x o x x x x",
	"GET /api/lms":                                   "- x x x o x x x x",
	"POST /api/lms":                                  "- x x x o x x x x",
	"POST /api/lms/{id}/delete":                      "- x x x o x x x x",
	"GET /api/lms/{id}/launches":                     "- x x x o x x x x",
	"POST /api/lms/launches/{id}/send":               "- x x x o x x x x",
}

func TestEveryRouteLetsInWhoItShould(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.instructorKeys(true) // else only an Admin has one (TestAnInstructorsLudusKeyIsTheAdminsToAllow)
	course := a.withFlags(l, admin)
	author := a.author("author@example.com")
	kim := a.opened(l.launch("kim", 0))
	own, _ := a.unitRange(kim, "flags", "one")
	launch := a.rangeLaunch(kim, "flags", "one", "")
	soc := a.organization(admin, "SOC", "owner@example.com")
	soc.trainer("trainer@example.com", soc.role("Analyst"))
	head := map[string][2]string{
		"owner": {"Cookie", soc.owner}, "trainer": {"Cookie", a.signIn("trainer@example.com")},
		"nobody": {"X-Nobody", "-"}, "learner": {"Cookie", a.addPerson("learner@example.com", false, false)}, "instructor": {"Cookie", a.addPerson("instructor@example.com", false, true)},
		"author": {"Cookie", author}, "admin": {"Cookie", admin}, "key": {"Authorization", "Bearer " + a.key(author)}, "launched": {"Cookie", kim},
	}

	routes := server.Routes()
	for _, r := range routes {
		if rights[r] == "" {
			t.Errorf("%s has no row: say who may", r)
		}
	}
	for r := range rights {
		if !slices.Contains(routes, r) {
			t.Errorf("%s has a row and is no route", r)
		}
	}

	hole := regexp.MustCompile(`\{[^}]*\}`)
	path := func(route, role string) string {
		ids := map[string]string{"{slug}": "none", "{key}": "none", "{path...}": "a.png", "{step}": "none", "{which}": "effective", "{action}": "none", "{resource...}": "statements"}
		if role == "launched" { // their own, so that only the list of routes decides
			ids["{slug}"], ids["{key}"], ids["{index}"] = "flags", "one", "0"
			switch {
			case strings.Contains(route, "/launches/"):
				ids["{id}"] = fmt.Sprint(launch)
			case strings.Contains(route, "/courses/"):
				ids["{id}"] = fmt.Sprint(course)
			case strings.Contains(route, "/ranges/"):
				ids["{id}"] = fmt.Sprint(own)
			}
		}
		return hole.ReplaceAllStringFunc(route, func(h string) string {
			if v := ids[h]; v != "" {
				return v
			}
			return "999999"
		})
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ask := func(route, role string, as [2]string) (int, string) {
		method, at, ok := strings.Cut(route, " ")
		if !ok {
			method, at = "GET", route
		}
		// No JSON, so that whoever is let in changes nothing.
		req, _ := http.NewRequestWithContext(t.Context(), method, a.url+path(at, role), strings.NewReader("{"))
		req.Header.Set(as[0], as[1])
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s as %s: %v", route, role, err)
		}
		defer res.Body.Close()
		var body struct{ Error string }
		if res.StatusCode >= 400 {
			json.NewDecoder(res.Body).Decode(&body)
		}
		return res.StatusCode, body.Error
	}
	try := func(route, role string) {
		want := strings.Fields(rights[route])
		if len(want) != len(roles) {
			t.Fatalf("%s: a row has one letter for each of %v", route, roles)
		}
		status, why := ask(route, role, head[role])
		got := map[int]string{401: "-", 403: "x"}[status]
		if got == "" {
			got = "o"
		}
		if got != want[slices.Index(roles, role)] {
			t.Errorf("%s as %s: %d %q, and the row says %s", route, role, status, why, want[slices.Index(roles, role)])
		}
		// The two narrow ways in are closed by their own lists, before the route is asked. /mcp takes no login at all.
		if narrow := map[string]string{"key": "an API key cannot do this", "launched": "you came from another LMS"}[role]; got == "x" && route != "/mcp" && narrow != "" && !strings.HasPrefix(why, narrow) {
			t.Errorf("%s as %s is refused by something else: %s", route, role, why)
		}
	}
	// The sites a person is shown are the ones the server lets them use, each named by a route of it.
	for role, x := range head {
		if role == "nobody" || role == "key" {
			continue
		}
		var want []any
		for _, s := range [][2]string{{"learn", "GET /api/home"}, {"arena", "GET /api/learn/courses"}, {"teach", "GET /api/teach/simulations"}, {"org", "GET /api/org"}, {"forge", "GET /api/forge"}, {"admin", "GET /api/settings"}} {
			if strings.Fields(rights[s[1]])[slices.Index(roles, role)] == "o" {
				want = append(want, s[0])
			}
		}
		if got := a.must(200, a.do("GET", "/api/me", nil, x[0], x[1]))["sites"].([]any); !slices.Equal(got, want) {
			t.Errorf("the sites of %s: %v, want %v", role, got, want)
		}
	}
	// These end what the others need: the unit's Range, the launch and the logins.
	last := []string{"POST /api/ranges/{id}/destroy", "POST /api/launched/leave", "POST /api/sessions/revoke", "POST /api/logout"}
	for _, route := range routes {
		for _, role := range roles {
			if rights[route] != "" && (!slices.Contains(last, route) || role == "key") { // a key reaches none of the last
				try(route, role)
			}
		}
	}
	for _, route := range last {
		for _, role := range []string{"nobody", "learner", "instructor", "author", "launched", "owner", "trainer", "admin"} { // an Admin signs all others out
			try(route, role)
		}
	}
}

// Someone who may not be here any more or not yet, gets one answer from every route: a login that ran out or is a disabled
// person's is none, nor is an invitation nobody accepted, and the key of someone who is no Author any more opens nothing
// but who they are.
func TestAnEndedRightOpensNoRoute(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	disabled := a.addPerson("disabled@example.com", true, true)
	_, invitation, _ := strings.Cut(a.must(201, a.invite(admin, "invited@example.com"))["url"].(string), "#")
	author := a.author("author@example.com")
	key := a.key(author)
	// Set in the database, so that the login and the key are still there: what refuses them is who they belong to.
	a.sql("UPDATE people SET disabled = $1 WHERE email = $2", true, "disabled@example.com")
	a.sql("UPDATE people SET is_author = $1 WHERE email = $2", false, "author@example.com")
	ask := func(route, header, value string) int {
		method, at, ok := strings.Cut(route, " ")
		if !ok {
			method, at = "GET", route
		}
		at = regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(at, "1")
		return a.do(method, at, nil, header, value).status
	}
	each := func(who, header, value string, want func(route string) int) {
		for _, route := range server.Routes() {
			if status := ask(route, header, value); status != want(route) && want(route) != 0 {
				t.Errorf("%s: %s: %d, want %d", who, route, status, want(route))
			}
		}
	}
	none := func(route string) int {
		if strings.HasPrefix(rights[route], "-") {
			return 401
		}
		return 0 // open to all
	}
	each("a disabled Admin", "Cookie", disabled, none)
	each("an invited person", "Cookie", "__Host-Http-guildhall_session="+invitation, none)
	each("the key of a former Author", "Authorization", "Bearer "+key, func(route string) int {
		if route == "GET /api/me" {
			return 200
		}
		return 403
	})
	a.later(identity.SessionTTL + time.Minute)
	each("an Admin's login that ran out", "Cookie", admin, none)
}
