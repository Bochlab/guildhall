package server

import (
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/lrs"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// endpoint is one address of Guildhall: its pattern, who may use it, and what answers whoever was let in.
type endpoint struct {
	pattern string
	who     *guard
	do      asked
}

// asked is a handler of someone who was let in: the person asking, or nobody on an open route.
type asked func(http.ResponseWriter, *http.Request, identity.Person)

// guard is who may use a route.
type guard struct {
	open    bool // no login is asked for
	may     func(identity.Person) bool
	works   func(identity.Login) bool                     // or, of who works in an Organization: that is no role of the person
	refusal string                                        // what anyone else is told
	refused func(*Server, *http.Request, identity.Person) // what a refusal ends, if anything
	within  time.Duration                                 // bounds the answer, the sign-in check included
}

var (
	open   = &guard{open: true}
	reader = &guard{open: true} // readRecords asks for a reader's own credential, which is no login

	everyone   = &guard{may: func(identity.Person) bool { return true }}
	instructor = &guard{may: staff, refusal: "only Admins and Instructors can do this"}
	author     = &guard{may: catalog.Author, refusal: "only Authors and Admins work in the Forge"}
	// previewer is an Author. The Previews of someone who is no Author any more end here, but not of one who works in
	// another role for now.
	previewer = &guard{may: catalog.Author, refusal: "only Authors and Admins can preview a Course",
		refused: func(s *Server, r *http.Request, p identity.Person) {
			if !s.mayAuthor(r, p.ID) {
				s.previews.Forget(p.ID)
			}
		}}
	// content is whoever works with Courses and Range designs as they are made: they read and download every release, and
	// nobody's results.
	content     = &guard{may: func(p identity.Person) bool { return staff(p) || catalog.Author(p) }, refusal: "only Authors, Instructors and Admins can do this"}
	admin       = &guard{may: isAdmin, refusal: "only Admins can do this"}
	adminInTime = &guard{may: isAdmin, refusal: admin.refusal, within: healthWithin}

	// owner runs an Organization, and trainer decides in a Work Role. Which one it is, the handler asks (package org).
	owner   = &guard{works: func(l identity.Login) bool { return l.Owner }, refusal: "only Owners of an Organization and Admins can do this"}
	trainer = &guard{works: func(l identity.Login) bool { return l.Owner || l.Trainer }, refusal: "only Owners, trainers and Admins work in Org"}
	// member looks at an Organization: whoever belongs to one, and those who work in it.
	member = &guard{works: func(l identity.Login) bool { return l.Member || trainer.lets(l) }, refusal: "only people of an Organization and Admins open Org"}
	// runner runs Simulations: staff, and the trainers of a Work Role, who have nothing else in Teach. Which ones, package
	// catalog says (RunsOf). chooser says who runs one: whoever may run it, and the Owners of its Work Role.
	runner  = &guard{works: func(l identity.Login) bool { return staff(l.Person) || l.Trainer }, refusal: "only Instructors, trainers and Admins run Simulations"}
	chooser = &guard{works: func(l identity.Login) bool { return runner.lets(l) || l.Owner }, refusal: "only those who run Simulations and Owners of an Organization can do this"}
	// holder is who may have an API key: for the Forge, or for the Organizations they run or only look at.
	holder = &guard{works: func(l identity.Login) bool { return member.lets(l) || catalog.Author(l.Person) }, refusal: "only Authors, people of an Organization and Admins have API keys"}
	// worker is whoever something waits for: they have a site besides Learn and Arena.
	worker = &guard{works: func(l identity.Login) bool { return trainer.lets(l) || content.lets(l) }, refusal: "only people who work in Teach, Org or the Forge can do this"}
)

// lets reports whether the guard lets in l.
func (g *guard) lets(l identity.Login) bool {
	if g.works != nil {
		return g.works(l)
	}
	return g.may(l.Person)
}

func isAdmin(p identity.Person) bool { return p.IsAdmin }

// sites are the six sites of the web app and who may enter each, by the guard its routes have: the menu shows a person
// what the server lets them do.
var sites = []struct {
	name string
	who  *guard
}{{"learn", everyone}, {"arena", everyone}, {"teach", runner}, {"org", member}, {"forge", author}, {"admin", admin}}

// sitesOf is where l may go. A login another LMS opened has its one Range Unit and no site.
func sitesOf(l identity.Login) []string {
	out := []string{}
	for _, x := range sites {
		if !l.LmsID.Valid && x.who.lets(l) {
			out = append(out, x.name)
		}
	}
	return out
}

// The reference marker identifies supported integrations beyond keyRoutes and the record reader. It grants no access.
// routes is every route of Guildhall's own address, and the one place that says who may use each: a route without a guard
// stops Guildhall at its start, and one without a row in rights_test.go fails that test. What a handler refuses beyond it
// depends on whose thing it is asked for. The one exception is the publisher site (delivery.go): its /{label}/ routes
// have an address of their own, know no login, and check a launch's one-use link and session.
func (s *Server) routes(ui fs.FS) []endpoint {
	all := []endpoint{
		{"GET /api/audit", admin, s.auditEvents},            // reference
		{"GET /api/audit/overview", admin, s.auditOverview}, // reference
		{"GET /api/live", open, public(s.live)},             // reference
		{"GET /api/ready", open, public(s.ready)},           // reference
		{"GET /api/health", adminInTime, s.health},
		{"POST /api/health/{action}", admin, s.healthAction},
		{"GET /api/setup", open, public(s.setupStatus)},
		{"POST /api/setup", open, public(s.setup)},
		{"POST /api/login", open, public(s.login)},
		{"POST /api/logout", open, public(s.logout)},
		{"POST /api/sessions/revoke", admin, s.revokeAll},
		{"GET /api/oidc/login", open, public(s.ssoStart)},
		{"GET /api/oidc/callback", open, public(s.ssoFinish)},
		{"GET /api/me", everyone, s.me},
		{"POST /api/view-as", everyone, sent(s.viewAs)},
		{"GET /api/status", everyone, s.status},
		{"GET /api/waiting", worker, s.waiting},
		{"GET /api/events", everyone, s.events},
		{"GET /api/forge/scenarios", author, shows(s.catalogErr, s.scenarios)},
		{"GET /api/forge/scenarios/choices", author, shows(s.catalogErr, s.scenarioChoices)},
		{"POST /api/forge/scenarios", author, sent(s.newScenario)},
		{"GET /api/teach/scenarios", runner, shows(s.catalogErr, s.scenarios)},
		{"POST /api/teach/simulations/{id}/ranges/{range}/retry", admin, s.removeSeat(ranges.RetrySeat)},
		{"POST /api/teach/simulations/{id}/ranges/{range}/clear", runner, s.removeSeat(ranges.ClearSeat)},
		{"POST /api/teach/simulations/{id}/ranges/{range}/destroy", runner, s.removeSeat(ranges.DestroySeat)},
		{"POST /api/teach/simulations/{id}/people", runner, sent(s.addParticipants)},
		{"POST /api/teach/simulations/{id}/approve", runner, sent(s.approveSeat)},
		{"POST /api/teach/simulations/{id}/seat", runner, sent(s.changeSeat)},
		{"POST /api/teach/simulations/{id}/who", chooser, sent(s.setRunners)},
		{"GET /api/teach/runners", chooser, s.onReach(s.runnerChoices)},
		{"GET /api/teach/simulations/{id}/ranges/{range}", runner, s.inspectSeat},
		{"GET /api/teach/simulations/{id}/ranges/{range}/watch", runner, s.watchSeat},
		{"POST /api/teach/simulations/{id}/ranges/{range}/desktop", runner, s.remoteSeat("desktop")},
		{"GET /api/teach/simulations/{id}/ranges/{range}/desktop/view", runner, s.remoteView("desktop")},
		{"POST /api/teach/simulations/{id}/ranges/{range}/console", runner, s.remoteSeat("console")},
		{"GET /api/teach/simulations/{id}/ranges/{range}/console/view", runner, s.remoteView("console")},
		{"GET /api/teach/choices", instructor, shows(s.catalogErr, s.choices)},
		{"GET /api/teach/simulations/page", runner, shows(s.catalogErr, s.simulationsPage)},
		{"GET /api/teach/simulations/{id}", runner, s.simulationList(false)},
		{"GET /api/teach/simulations", runner, s.simulationList(false)},
		{"POST /api/teach/simulations", runner, sent(s.schedule)},
		{"POST /api/learn/simulations/{id}/submit", everyone, sent(s.submitSimulation)},
		{"POST /api/learn/simulations/{id}/help", everyone, sent(s.askSimulation)},
		{"GET /api/teach/simulations/{id}/guide", runner, s.simulationGuide},
		{"POST /api/teach/simulations/{id}/help", runner, sent(s.assistSimulation)},
		{"GET /api/learn/simulations/{id}", everyone, s.simulationList(true)},
		{"GET /api/learn/simulations", everyone, s.simulationList(true)},
		{"POST /api/teach/simulations/{id}/deploy", runner, s.simulationAction("deploy")},
		{"POST /api/teach/simulations/{id}/launch", runner, s.simulationAction("launch")},
		{"POST /api/teach/simulations/{id}/end", runner, s.simulationAction("end")},
		{"POST /api/teach/simulations/{id}/reschedule", runner, s.simulationAction("reschedule")},
		{"POST /api/teach/simulations/{id}/cancel", runner, s.simulationAction("cancel")},
		{"GET /api/org", trainer, s.onReach(s.orgSite)},
		{"GET /api/org/chart", member, s.onReach(s.orgChart)},
		{"GET /api/org/people/{id}/profile", member, s.onReach(s.orgProfile)},
		{"GET /api/org/simulations", trainer, s.onReach(s.roleRuns)},
		{"GET /api/org/{id}", owner, s.onReach(s.orgPage)},
		{"GET /api/org/{id}/people/page", owner, s.onReach(s.orgPeople)},
		{"GET /api/org/{id}/accounts", owner, s.onReach(s.orgAccounts)},
		{"POST /api/org/{id}/people", owner, sent(s.changeOrgPeople)},
		{"POST /api/org/{id}/invites", owner, sent(s.orgInvite)},
		{"POST /api/org/{id}/roles", owner, sent(s.createRole)},
		{"POST /api/org/{id}/levels", owner, sent(s.setLevels)},
		{"POST /api/org/{id}/teams", owner, sent(s.createTeam)},
		{"POST /api/org/{id}", owner, sent(s.changeOrganization)},
		{"GET /api/work-roles/{id}", trainer, s.onReach(s.workRole)},
		{"POST /api/work-roles/{id}", owner, sent(s.changeRole)},
		{"GET /api/work-roles/{id}/holders/page", member, s.onReach(s.roleHolders)},
		{"GET /api/work-roles/{id}/choices", trainer, s.onReach(s.roleChoices)},
		{"POST /api/work-roles/{id}/trainers", trainer, sent(s.setTrainer)},
		{"GET /api/work-roles/{id}/people/{person}", trainer, s.onReach(s.roleHistory)},
		{"POST /api/work-roles/{id}/people/{person}/{decision}", trainer, sent(s.decideRole)},
		{"GET /api/work-roles/{id}/people/{person}/way", trainer, s.onReach(s.roleWay)},
		{"POST /api/work-roles/{id}/people/{person}/signatures", trainer, sent(s.signItems)},
		{"POST /api/work-roles/{id}/people/{person}/signatures/{signature}/withdraw", trainer, sent(s.withdrawSignature)},
		{"GET /api/org/simulations/{id}/items", trainer, s.onReach(s.runItems)},
		{"GET /api/org/{id}/readiness", member, s.onReach(s.readiness)},
		{"GET /api/org/{id}/standings/page", owner, s.onReach(s.standings)},
		{"GET /api/org/{id}/standings/file", owner, s.standingsFile},
		{"POST /api/org/{id}/targets", owner, sent(s.setTarget)},
		{"GET /api/org/{id}/examples", owner, s.onReach(s.examples)},
		{"POST /api/org/{id}/examples", owner, sent(s.addExamples)},
		{"POST /api/org/{id}/examples/remove", owner, sent(s.removeExamples)},
		{"GET /api/org/choices", trainer, s.onReach(s.pipelineChoices)},
		{"POST /api/work-roles/{id}/pipeline", owner, sent(s.setPipeline)},
		{"GET /api/work-roles/{id}/skillbook", member, s.onReach(s.skillbook)},
		{"GET /api/work-roles/{id}/skillbook/{number}", member, s.onReach(s.skillbookVersion)},
		{"POST /api/work-roles/{id}/skillbook/changes", trainer, sent(s.changeSkillbook)},
		{"POST /api/work-roles/{id}/skillbook/{decision}", trainer, sent(s.decideSkillbook)},
		{"GET /api/learn/roles/{id}", everyone, s.learnRole},
		{"GET /api/learn/roles", everyone, shows(s.readErr, s.learnRoles)},
		{"POST /api/learn/roles/{id}/{step}", everyone, sent(s.askRole)},
		{"GET /api/organizations", admin, shows(s.readErr, s.organizations)},
		{"POST /api/organizations", admin, sent(s.createOrganization)},
		{"POST /api/organizations/{id}", admin, sent(s.changeOrganization)},
		{"POST /api/organizations/{id}/owners", admin, sent(s.setOwner)},
		{"GET /api/home", everyone, s.home},
		{"GET /api/learn/history/page", everyone, s.history},
		{"POST /api/learn/courses/{slug}/start", everyone, sent(s.startCourse)},
		{"GET /api/teaching/active", instructor, shows(s.catalogErr, s.activeCourses)},
		{"GET /api/teaching/counts", instructor, shows(s.catalogErr, s.teachingCounts)},
		{"GET /api/courses/{id}/guide", instructor, s.guide},
		{"POST /api/courses/{id}/guide", instructor, sent(s.writeGuide)},
		{"POST /api/me/name", everyone, sent(s.setOwnName)},
		{"GET /api/names", everyone, s.names},
		{"POST /api/people/{id}/name", admin, onID(s.setName)},
		{"POST /api/me/password", everyone, sent(s.changePassword)},
		{"POST /api/me/ludus-key", instructor, s.ludusKey},
		{"POST /api/invites", instructor, sent(s.invite)},
		{"POST /api/invites/{id}/delete", instructor, onID(s.takeBackInvite)},
		{"POST /api/invite/accept", open, public(s.acceptInvite)},
		{"POST /api/reset/accept", open, public(s.resetPassword)},
		{"GET /api/people", instructor, shows(s.readErr, s.people)},
		{"GET /api/people/page", instructor, shows(s.readErr, s.peoplePage)},
		{"GET /api/people/{id}", admin, onID(s.onePerson)},
		{"POST /api/people/{id}", admin, onID(s.updatePerson)},
		{"POST /api/people/{id}/ludus-user", admin, onID(s.linkLudusUser)},
		{"POST /api/people/{id}/sso-link", admin, onID(s.ssoLink)},
		{"POST /api/people/{id}/reset-link", admin, onID(s.resetLink)},
		{"POST /api/people/{id}/delete-ludus-user", admin, onID(s.deleteLudusUser)},
		{"POST /api/people/{id}/delete", admin, onID(s.deletePerson)},
		{"POST /api/people/{id}/erase", admin, onID(s.erasePerson)},
		{"GET /api/people/{id}/impact", admin, onID(s.personImpact)},
		{"POST /api/records/exports", admin, s.startExport},               // reference
		{"GET /api/records/exports", admin, shows(s.readErr, s.exports)},  // reference
		{"GET /api/records/exports/{id}", admin, s.exportPage},            // reference
		{"GET /api/records/exports/{id}/file", admin, onID(s.exportFile)}, // reference
		{"GET /api/records/actors", admin, s.exportActors},                // reference
		{"GET /api/classes", instructor, shows(s.classErr, s.classes)},
		{"POST /api/classes", instructor, sent(s.createClass)},
		{"POST /api/classes/{id}", admin, onID(s.renameClass)},
		{"POST /api/classes/{id}/people", instructor, sent(s.changeLearners)},
		{"POST /api/classes/{id}/learners", instructor, onID(s.setLearner)},
		{"POST /api/classes/{id}/instructors", instructor, onID(s.setInstructor)},
		{"POST /api/classes/{id}/delete", admin, onID(s.deleteClass)},
		{"GET /api/classes/{id}/progress", instructor, shows(s.classErr, s.classProgress)}, // reference
		{"GET /api/ludus", admin, s.ludusLink},
		{"GET /api/ludus/sources", admin, s.ludusSources}, // reference
		{"GET /api/ludus/library", admin, s.library},
		{"POST /api/ludus/library/templates/review", admin, s.libraryTemplate},
		{"POST /api/ludus/library/templates/approve", admin, s.libraryTemplate},
		{"GET /api/ludus/galaxy", admin, s.galaxyPins},
		{"POST /api/ludus/galaxy/review", admin, s.reviewGalaxy},
		{"POST /api/ludus/galaxy/install", admin, s.installGalaxy},
		{"GET /api/ludus/library/offers", admin, s.libraryOffers},
		{"POST /api/ludus", admin, sent(s.connectLudus)},
		{"POST /api/ludus/look", admin, sent(s.lookAtLudus)},
		{"POST /api/ludus/trust", admin, sent(s.trustCertificate)},
		{"POST /api/ludus/endpoint", admin, s.setLudusEndpoint},
		{"GET /api/me/keys", holder, s.keys},
		{"POST /api/me/keys", holder, sent(s.createKey)},
		{"POST /api/me/keys/{id}/delete", everyone, s.deleteKey},
		{"/mcp", holder, s.mcp},
		{"GET /api/forge", author, s.forge},
		{"GET /api/forge/paths", author, shows(s.catalogErr, s.paths)},
		{"GET /api/forge/paths/courses", author, shows(s.catalogErr, s.pathCourses)},
		{"POST /api/forge/paths", author, s.changePath("save")},
		{"POST /api/forge/paths/publish", admin, s.changePath("publish")},
		{"POST /api/forge/paths/hide", admin, s.changePath("hide")},
		{"GET /api/forge/instructions", author, s.forgeInstructions},
		{"GET /api/forge/skills", author, s.forgeSkills},
		{"GET /api/forge/skills/{name}", author, s.forgeSkill},
		{"GET /api/forge/templates", author, s.templates},
		{"GET /api/forge/config-schema", author, s.configSchema},
		{"POST /api/forge/projects", author, sent(s.createProject)},
		{"POST /api/forge/archives", author, s.importArchive},
		{"GET /api/forge/ready", author, shows(s.catalogErr, s.readyMade)},
		{"POST /api/forge/ready", admin, sent(s.publishReadyMade)},
		{"POST /api/forge/ready/courses", admin, sent(s.publishReadyCourses)},
		{"GET /api/forge/ready/{slug}/banner", admin, s.readyBanner},
		{"POST /api/forge/ready/templates", admin, s.buildReadyMade},
		{"GET /api/forge/projects/{id}", author, s.project},
		{"GET /api/forge/projects/{id}/progress", author, s.projectProgress},
		{"GET /api/forge/projects/{id}/revisions", author, s.revisions},
		{"GET /api/forge/projects/{id}/files/{revision}/{path...}", author, s.projectFile},
		{"GET /api/forge/projects/{id}/compare", author, s.compareProject},
		{"GET /api/forge/projects/{id}/answers", author, shows(s.catalogErr, s.wrongAnswers)},
		{"GET /api/forge/projects/{id}/reports", author, shows(s.catalogErr, s.learnerReports)},
		{"POST /api/forge/projects/{id}/reports/{report}/close", author, sent(s.closeReport)},
		{"POST /api/forge/projects/{id}/comments/{comment}", author, sent(s.answerComment)},
		{"POST /api/forge/projects/{id}/save", author, s.saveProject},
		{"POST /api/forge/projects/{id}/restore", author, sent(s.restoreProject)},
		{"POST /api/forge/projects/{id}/clear", author, sent(s.clearRevisions)},
		{"POST /api/forge/projects/{id}/delete", author, s.deleteProject},
		{"POST /api/forge/projects/{id}/preview", previewer, onLogin(s.startPreview)},
		{"POST /api/forge/projects/{id}/release", author, sent(s.makeRelease)},
		{"GET /api/forge/releases/{id}", author, s.release},
		{"POST /api/forge/releases/{id}/test", author, sent(s.testRelease)},
		{"POST /api/forge/tests/{id}/solved", author, sent(s.testSolved)},
		{"POST /api/forge/ranges/{id}/destroy", author, s.destroyTestRange},
		{"POST /api/forge/releases/{id}/review/{step}", author, s.reviewRelease},
		{"POST /api/forge/sources", author, sent(s.linkSource)},
		{"POST /api/forge/sources/{id}/pull", author, s.pullSource},
		{"POST /api/forge/sources/{id}/unlink", author, s.unlinkSource},
		{"GET /api/previews/{id}", previewer, onLogin(s.getPreview)},
		{"POST /api/previews/{id}/end", previewer, onLogin(s.endPreview)},
		{"GET /api/previews/{id}/files/{path...}", previewer, onLogin(s.previewFile)},
		{"POST /api/previews/{id}/aus/{index}/launch", previewer, onLogin(s.launchPreviewAU)},
		{"POST /api/previews/{id}/launches/{n}/{action}", previewer, onLogin(s.previewAU)},
		{"GET /api/previews/{id}/launches/{n}/files/{path...}", previewer, onLogin(s.previewAUFile)},
		{"GET /api/courses", content, shows(s.catalogErr, s.courses)},
		{"GET /api/courses/page", content, shows(s.catalogErr, s.coursesPage)},
		{"POST /api/courses/{id}/retire", admin, s.retireCourse},
		{"POST /api/courses/{id}/bring-back", admin, s.bringBack(true)},
		{"POST /api/courses/{id}/move", instructor, sent(s.moveCourse)},
		{"GET /api/courses/{id}/files", content, shows(s.catalogErr, s.courseFiles)},
		{"GET /api/courses/{id}/files/{path...}", everyone, s.courseFile},
		{"GET /api/courses/{id}/package", content, shows(s.catalogErr, s.coursePackage)},
		{"GET /api/courses/{id}/reach", instructor, shows(s.catalogErr, s.courseReach)},
		{"GET /api/courses/{id}/package/{which}", content, s.coursePackageFile},
		{"POST /api/courses/{id}/visibility", admin, sent(s.setCourseVisibility)},
		{"POST /api/courses/{id}/scoreboard", instructor, sent(s.setCourseScoreboard)},
		{"GET /api/courses/{id}/trainees", instructor, shows(s.catalogErr, s.courseTrainees)},
		{"GET /api/courses/{id}/trainees/{person}", instructor, s.traineeAttempts},
		{"GET /api/courses/{id}/trainees/{person}/timeline", instructor, s.timeline},
		{"GET /api/courses/{id}/report", instructor, shows(s.catalogErr, s.courseReport)},
		{"GET /api/courses/{id}/misses", instructor, shows(s.catalogErr, s.courseMisses)},
		{"GET /api/learn/campaigns/{id}/portfolio", everyone, shows(s.portfolioErr, s.learnerPortfolio)}, // reference
		{"POST /api/learn/campaigns/{id}/portfolio", everyone, sent(s.submitCampaignPortfolio)},          // reference
		{"GET /api/learn/courses", everyone, s.learnCourses},
		{"GET /api/learn/courses/{slug}", everyone, s.learnCourse},
		{"GET /api/learn/courses/{slug}/notebook", everyone, s.courseNotebook},      // reference
		{"POST /api/learn/courses/{slug}/notebook", everyone, s.saveCourseNotebook}, // reference
		{"GET /api/learn/courses/{slug}/scoreboards", everyone, shows(s.catalogErr, s.scoreboards)},
		{"POST /api/learn/courses/{slug}/units/{key}/launch", everyone, s.launchUnit},
		{"POST /api/learn/courses/{slug}/aus/{index}/launch", everyone, sent(s.launchAU)},
		{"POST /api/learn/courses/{slug}/units/{key}/hint", everyone, sent(s.openHint)},
		{"POST /api/learn/courses/{slug}/units/{key}/report", everyone, sent(s.reportUnit)},
		{"GET /api/learn/courses/{slug}/outcomes", everyone, shows(s.catalogErr, s.auOutcomes)},
		{"GET /api/learn/launches/{id}", everyone, s.launchStatus},
		{"POST /api/learn/launches/{id}/start", everyone, s.startAU},
		{"POST /api/learn/launches/{id}/responses", everyone, sent(s.respondAU)},
		{"POST /api/learn/launches/{id}/state", everyone, sent(s.saveAU)},
		{"POST /api/learn/launches/{id}/complete", everyone, shows(s.auErr, s.completeAU)},
		{"POST /api/learn/launches/{id}/close", everyone, s.closeAU},
		{"POST /api/learn/launches/{id}/submit", everyone, s.submitAU},
		{"GET /api/learn/launches/{id}/files/{path...}", everyone, s.auFile},
		{"GET /api/teach", instructor, shows(s.assignmentErr, s.teachHome)},
		{"GET /api/assignments/page", instructor, shows(s.assignmentErr, s.assignmentsPage)},
		{"GET /api/assignments/{id}", instructor, shows(s.assignmentErr, s.assignment)},
		{"GET /api/assignments/{id}/impact", instructor, shows(s.assignmentErr, s.removalImpact)},
		{"GET /api/assignments/{id}/rubric", instructor, shows(s.portfolioErr, s.campaignRubric)},              // reference
		{"POST /api/assignments/{id}/rubric", instructor, sent(s.attachCampaignRubric)},                        // reference
		{"GET /api/assignments/{id}/portfolios/{person}", instructor, shows(s.portfolioErr, s.staffPortfolio)}, // reference
		{"POST /api/assignments/{id}/portfolios/{person}", instructor, sent(s.markCampaignPortfolio)},          // reference
		{"POST /api/assignments", instructor, sent(s.createAssignment)},
		{"POST /api/assignments/{id}", instructor, sent(s.changeAssignment)},
		{"POST /api/assignments/{id}/delete", instructor, s.removeAssignment},
		{"POST /api/assignments/{id}/people/{person}/end", instructor, s.endExam},
		{"GET /api/reviews", instructor, shows(s.reviewErr, s.reviews)},
		{"GET /api/reviews/{id}/{person}", instructor, shows(s.reviewErr, s.review)},
		{"POST /api/reviews/{id}/{person}", instructor, sent(s.signOff)},
		{"GET /api/blueprints", content, shows(s.catalogErr, s.blueprints)},
		{"GET /api/blueprints/page", content, shows(s.catalogErr, s.designsPage)},
		{"GET /api/blueprints/{id}/banner", everyone, s.banner},
		{"POST /api/me/avatar", everyone, sent(s.setAvatar)},
		{"GET /api/designs", everyone, shows(s.catalogErr, s.designs)},
		{"POST /api/blueprints/{id}/retire", instructor, s.retireBlueprint},
		{"POST /api/blueprints/{id}/bring-back", instructor, s.bringBack(false)},
		{"POST /api/blueprints/{id}/visibility", instructor, sent(s.setBlueprintVisibility)},
		{"GET /api/dependencies", admin, shows(s.catalogErr, s.dependencies)},
		{"GET /api/dependencies/{id}/files", admin, shows(s.catalogErr, s.dependencyFiles)},
		{"POST /api/dependencies/{id}/install", admin, s.installDependency},
		{"GET /api/settings", admin, shows(s.rangeErr, s.settings)},
		{"POST /api/settings/watchers", admin, sent(s.setWatchersShown)},
		{"POST /api/settings", admin, sent(s.setSettings)},
		{"GET /api/settings/records", admin, s.recordStore},
		{"POST /api/settings/records/readers", admin, sent(s.addReader)},
		{"POST /api/settings/records/readers/{id}/delete", admin, s.removeReader},
		{"POST /api/settings/records/copy", admin, sent(s.setCopy)},
		{lrs.Base + "{resource...}", reader, public(s.readRecords)},
		{"GET /api/courses/{id}/export", content, s.exportCourse},
		{"POST /api/launched/look", open, public(s.lookAtLaunch)},
		{"POST /api/launched", open, public(s.openLaunch)},
		{"GET /api/launched", open, public(s.launchedView)},
		{"POST /api/launched/leave", open, public(s.leaveLaunch)},
		{"GET /api/lms", admin, shows(s.lmsErr, s.listLMS)},
		{"POST /api/lms", admin, sent(s.saveLMS)},
		{"POST /api/lms/{id}/delete", admin, s.deleteLMS},
		{"GET /api/lms/{id}/launches", admin, shows(s.lmsErr, s.lmsLaunches)},
		{"POST /api/lms/launches/{id}/send", admin, s.sendAgain},
		{"POST /api/ranges", everyone, sent(s.launch)},
		{"GET /api/ranges", everyone, shows(s.rangeErr, s.listRanges)},
		{"GET /api/ranges/page", admin, shows(s.rangeErr, s.rangesPage)},
		{"GET /api/ranges/{id}", everyone, onRange(s.getRange)},
		{"GET /api/ranges/{id}/log", everyone, onRange(s.rangeLog)},
		{"POST /api/ranges/{id}/destroy", everyone, s.destroyRange},
		{"POST /api/ranges/{id}/extend", everyone, onRange(s.extendRange)},
		{"GET /api/ranges/{id}/topology", everyone, onRange(s.topology)},
		{"POST /api/ranges/{id}/power", everyone, onRange(s.power)},
		{"POST /api/ranges/{id}/reset", everyone, onRange(s.resetRange)},
		{"GET /api/ranges/{id}/rdp", everyone, onRange(s.rdp)},
		{"GET /api/ranges/{id}/wireguard", everyone, onRange(s.wireGuard)},
		{"POST /api/ranges/{id}/console", everyone, onRange(s.console)},
		{"GET /api/ranges/{id}/console/view", everyone, onRange(s.consoleView)},
		{"POST /api/ranges/{id}/desktop", everyone, onRange(s.desktop)},
		{"GET /api/ranges/{id}/desktop/view", everyone, onRange(s.desktopView)},
		{"GET /api/ranges/{id}/share", everyone, onRange(s.shareScreen)},
		{"GET /api/outside-ranges", everyone, shows(s.rangeErr, s.listOutside)},
		{"/api/", open, func(w http.ResponseWriter, r *http.Request, _ identity.Person) {
			fail(w, http.StatusNotFound, "not found")
		}},
	}
	if ui != nil {
		all = append(all, endpoint{"/", open, public(site(ui))})
	}
	return all
}

// register puts the routes on mux, each behind its guard.
func (s *Server) register(mux *http.ServeMux, all []endpoint) error {
	for _, rt := range all {
		if rt.who == nil || !rt.who.open && rt.who.may == nil && rt.who.works == nil {
			return fmt.Errorf("server: %s does not say who may use it", rt.pattern)
		}
		var h http.Handler = s.guarded(rt)
		if rt.who.within > 0 {
			h = http.TimeoutHandler(h, rt.who.within, healthLate)
		}
		if slices.Contains(watched, rt.pattern) {
			h = tagged(h)
		}
		mux.Handle(rt.pattern, h)
	}
	return nil
}

// guarded lets in whom the route's guard says. Anyone else is told who may, and it goes to the audit.
func (s *Server) guarded(rt endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if rt.who.open {
			rt.do(w, r, identity.Person{})
			return
		}
		l, ok := s.asking(w, r)
		if !ok {
			return
		}
		p := l.Person
		if !rt.who.lets(l) {
			if rt.who.refused != nil {
				rt.who.refused(s, r, p)
			}
			s.forbid(w, r, p, rt.who.refusal)
			return
		}
		rt.do(w, r, p)
	}
}

// public is a handler that asks for nobody.
func public(h http.HandlerFunc) asked {
	return func(w http.ResponseWriter, r *http.Request, _ identity.Person) { h(w, r) }
}

// shows is a handler that only reads: it sends what get finds, or what refused says of its error.
func shows(refused func(http.ResponseWriter, error) bool, get func(*http.Request, identity.Person) (any, error)) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		v, err := get(r, p)
		if refused(w, err) {
			reply(w, http.StatusOK, v)
		}
	}
}

// sent is a handler of the JSON body of the request.
func sent[T any](h func(http.ResponseWriter, *http.Request, identity.Person, T)) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		var req T
		if decode(w, r, &req) {
			h(w, r, p, req)
		}
	}
}

// onID is a handler of the person or class whose ID is in the path.
func onID(h func(http.ResponseWriter, *http.Request, identity.Person, int64)) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			fail(w, http.StatusNotFound, identity.ErrNoPerson.Error())
			return
		}
		h(w, r, p, id)
	}
}

// onRange is a handler of the Range in the path: whose it is, the handler asks.
func onRange(h func(http.ResponseWriter, *http.Request, identity.Person, int64)) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		if id, ok := rangeID(w, r); ok {
			h(w, r, p, id)
		}
	}
}

// onLogin is a handler that needs the login's key too, as a Preview belongs to one login.
func onLogin(h func(http.ResponseWriter, *http.Request, identity.Person, string)) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		c, _ := r.Cookie(sessionCookie) // person found the login by it
		h(w, r, p, catalog.SessionKey(c.Value))
	}
}
