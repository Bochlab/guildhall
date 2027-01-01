package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// WithAudit is where allowlisted events are kept. Required.
func WithAudit(l *audit.Log) Option { return func(s *Server) { s.audits = l } }

// maxFilter bounds each filter; a stored target (kind, ":", at most 254 bytes) always fits.
const maxFilter = 300

type requestKey struct{}

// withRequestID gives every request an ID, in its X-Request-Id answer header, its audit events and its audit log
// lines, so an operator can find what one request did. Guildhall makes it; one a client or proxy sends is not used.
func withRequestID(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := rand.Text()
		w.Header().Set("X-Request-Id", id)
		h.ServeHTTP(&answer{ResponseWriter: w}, r.WithContext(context.WithValue(r.Context(), requestKey{}, id)))
	})
}

func requestID(r *http.Request) string {
	id, _ := r.Context().Value(requestKey{}).(string)
	return id
}

// rule is how an allowlisted action is kept: its target is kind:<the value of key in the audit line>, or kind alone
// when key is empty; outcome is ok unless set here, or unless the line carries "outcome" (ok, denied or failed).
// A rule with destroy also keeps a Range destroy's cause from the line: owner_id, ludus_range_id and a
// reason from the closed set in package ranges.
type rule struct {
	key, kind, outcome string
	destroy            bool
	why                bool // keeps the line's reason, which is Guildhall's own words
}

// allowlist is every action the local audit keeps: identity, changes to shared content and settings, approvals,
// player launches, destroy requests and refusals. Only the target and the cause fields for destroy requests are
// taken from the details. Actions outside the list stay in the diagnostic log.
var allowlist = map[string]rule{
	"scenario.create":       {key: "scenario", kind: "scenario"},
	"simulation.schedule":   {key: "simulation", kind: "simulation"},
	"simulation.deploy":     {key: "simulation", kind: "simulation"},
	"simulation.launch":     {key: "simulation", kind: "simulation"},
	"simulation.end":        {key: "simulation", kind: "simulation"},
	"simulation.reschedule": {key: "simulation", kind: "simulation"},
	"simulation.cancel":     {key: "simulation", kind: "simulation"},
	// Who may run a Simulation: why is what it was given to. For a person, why is the Simulation.
	"simulation.who":           {key: "simulation", kind: "simulation", why: true},
	"simulation.add_runner":    {key: "person", kind: "person", why: true},
	"simulation.remove_runner": {key: "person", kind: "person", why: true},
	"simulation.lead":          {key: "person", kind: "person", why: true},
	// Its participants.
	"simulation.add":     {key: "person", kind: "person", why: true},
	"simulation.suspend": {key: "person", kind: "person", why: true},
	"simulation.restore": {key: "person", kind: "person", why: true},
	"simulation.remove":  {key: "person", kind: "person", why: true},
	"simulation.readmit": {key: "person", kind: "person", why: true},

	// Who was at the Workstation of a participant, and which Simulation they run.
	"simulation.watch":       {key: "range", kind: "range", why: true},
	"simulation.control":     {key: "range", kind: "range", why: true},
	"simulation.control_end": {key: "range", kind: "range", why: true},
	"simulation.remote":      {key: "range", kind: "range", why: true},
	"simulation.remote_end":  {key: "range", kind: "range", why: true},

	"path.save":    {key: "path", kind: "path"},
	"path.publish": {key: "path", kind: "path"},
	"path.hide":    {key: "path", kind: "path"},
	"guide.read":   {key: "course", kind: "course"},
	"guide.write":  {key: "course", kind: "course"},
	// Identity.
	"setup.first_admin":              {key: "person", kind: "person"},
	"setup.refused":                  {kind: "setup", outcome: audit.Denied},
	"login":                          {kind: "login"},
	"login.refused":                  {kind: "login", outcome: audit.Denied},
	"logout":                         {kind: "login"},
	"login.oidc":                     {kind: "sso"},
	"login.oidc_refused":             {kind: "sso", outcome: audit.Denied},
	"sessions.revoke_all":            {kind: "sessions"},
	"person.invite":                  {key: "person", kind: "person"},
	"person.take_back_invite":        {key: "person", kind: "person"},
	"person.accept_invite":           {kind: "invite"},
	"person.accept_invite_refused":   {kind: "invite", outcome: audit.Denied},
	"person.reset_link":              {key: "person", kind: "person"},
	"person.reset_password":          {kind: "password"},
	"person.reset_password_refused":  {kind: "password", outcome: audit.Denied},
	"person.update":                  {key: "person", kind: "person"},
	"person.sso_link":                {key: "person", kind: "person"},
	"person.link_ludus_user":         {key: "person_id", kind: "person"},
	"person.delete_ludus_user":       {key: "person", kind: "person"},
	"person.delete":                  {key: "person", kind: "person"},
	"person.delete_refused":          {key: "person_id", kind: "person", outcome: audit.Denied},
	"person.erase":                   {key: "person_id", kind: "person"},
	"person.erase_refused":           {key: "person_id", kind: "person", outcome: audit.Denied},
	"person.change_password":         {kind: "password"},
	"person.change_password_refused": {kind: "password", outcome: audit.Denied},
	"person.show_ludus_key":          {key: "user_id", kind: "ludus_user"},
	"lms.save":                       {key: "lms", kind: "lms"},
	"lms.delete":                     {key: "lms", kind: "lms"},
	"lms.launch":                     {key: "launch", kind: "lms_launch"},
	"lms.launch_refused":             {key: "lms", kind: "lms", outcome: audit.Denied, why: true},
	"lms.send_again":                 {key: "launch", kind: "lms_launch"},
	"catalog.export_course":          {key: "course", kind: "course"},
	"person.name":                    {key: "person", kind: "person"},
	// Organizations and Work Roles: why is the Organization or the Work Role. What people wrote as a reason stays with the
	// decision (work_role_events).
	"organization.create":        {key: "organization", kind: "organization"},
	"organization.change":        {key: "organization", kind: "organization"},
	"organization.levels":        {key: "organization", kind: "organization"},
	"organization.retire":        {key: "organization", kind: "organization"},
	"organization.bring_back":    {key: "organization", kind: "organization"},
	"organization.add_person":    {key: "person", kind: "person", why: true},
	"organization.move_person":   {key: "person", kind: "person", why: true},
	"organization.remove_person": {key: "person", kind: "person", why: true},
	"organization.add_owner":     {key: "person", kind: "person", why: true},
	"organization.remove_owner":  {key: "person", kind: "person", why: true},
	"role.create":                {key: "role", kind: "role", why: true},
	"role.change":                {key: "role", kind: "role"},
	"role.archive":               {key: "role", kind: "role"},
	"role.bring_back":            {key: "role", kind: "role"},
	"role.add_trainer":           {key: "person", kind: "person", why: true},
	"role.remove_trainer":        {key: "person", kind: "person", why: true},
	"role.ask":                   {key: "role", kind: "role"},
	"role.withdraw":              {key: "role", kind: "role"},
	"role.approve":               {key: "person", kind: "person", why: true},
	"role.decline":               {key: "person", kind: "person", why: true},
	"role.assign":                {key: "person", kind: "person", why: true},
	"role.end":                   {key: "person", kind: "person", why: true},
	"role.pipeline":              {key: "role", kind: "role"},
	// The way through a Work Role: its Skillbook, signatures and certification.
	"role.ask-skillbook": {key: "role", kind: "role"}, "role.withdraw-skillbook": {key: "role", kind: "role"}, "role.submit": {key: "role", kind: "role"},
	"role.qualify": {key: "person", kind: "person", why: true}, "role.open-skillbook": {key: "person", kind: "person", why: true},
	"role.decline-skillbook": {key: "person", kind: "person", why: true}, "role.certify": {key: "person", kind: "person", why: true}, "role.return": {key: "person", kind: "person", why: true},
	"skillbook.sign": {key: "person", kind: "person", why: true}, "skillbook.withdraw_signature": {key: "person", kind: "person", why: true},
	"skillbook.change": {key: "role", kind: "role", why: true}, "skillbook.send": {key: "role", kind: "role", why: true}, "skillbook.return": {key: "role", kind: "role", why: true},
	"skillbook.publish": {key: "role", kind: "role", why: true}, "skillbook.drop": {key: "role", kind: "role", why: true},
	"simulation.approve": {key: "person", kind: "person", why: true}, "simulation.take_back_approval": {key: "person", kind: "person", why: true},
	"organization.target": {key: "organization", kind: "organization", why: true},
	// An example team that came with Guildhall: why is which. One that is gone has no name any more, so the Organization it
	// was in is named.
	"organization.add_example":    {key: "organization", kind: "organization", why: true},
	"organization.remove_example": {key: "organization", kind: "organization", why: true},
	"organization.export":         {key: "organization", kind: "organization"},
	"class.organization":          {key: "class", kind: "class", why: true},
	"class.create":                {key: "class", kind: "class"},
	"class.rename":                {key: "class", kind: "class"},
	"class.delete":                {key: "class", kind: "class"},
	"class.add_learner":           {key: "person", kind: "person", why: true}, // why is the Class
	"class.remove_learner":        {key: "person", kind: "person", why: true},
	"class.add_instructor":        {key: "person", kind: "person", why: true},
	"class.remove_instructor":     {key: "person", kind: "person", why: true},
	// Shared content, settings and the Ludus link.
	// The Forge.
	"forge.save": {key: "project", kind: "project"}, "forge.clear": {key: "project", kind: "project"}, "forge.delete": {key: "project", kind: "project"},
	"forge.link": {key: "source", kind: "source"}, "forge.pull": {key: "source", kind: "source"}, "forge.unlink": {key: "source", kind: "source"},
	"forge.release": {key: "release", kind: "release"}, "forge.test": {key: "release", kind: "release"}, "forge.solved": {key: "test", kind: "test"},
	"forge.submit": {key: "release", kind: "release"}, "forge.return": {key: "release", kind: "release"},
	"forge.code": {key: "release", kind: "release"}, "forge.publish": {key: "release", kind: "release"}, "forge.bring_back": {key: "release", kind: "release"},
	"forge.approve": {key: "release", kind: "release"}, "forge.approve_untested": {key: "release", kind: "release"},
	"forge.ready_made": {kind: "ready_made"}, // the button: what each release of it skipped is in docs/dev/forge.md
	"key.create":       {key: "key", kind: "key"}, "key.delete": {key: "key", kind: "key"},
	"settings.second_person_on": {kind: "settings"}, "settings.second_person_off": {kind: "settings"},
	"settings.instructor_keys_on": {kind: "settings"}, "settings.instructor_keys_off": {kind: "settings"},
	"settings.watchers_shown_on": {kind: "settings"}, "settings.watchers_shown_off": {kind: "settings"},
	"catalog.blueprint_visibility": {key: "slug", kind: "blueprint"},
	"catalog.course_visibility":    {key: "slug", kind: "course"},
	"catalog.course_scoreboard":    {key: "slug", kind: "course"},
	"catalog.install_dependency":   {key: "dependency", kind: "dependency"},
	"catalog.approve_galaxy":       {key: "package", kind: "galaxy", why: true},
	"catalog.approve_template":     {key: "package", kind: "template", why: true},
	"catalog.install_galaxy":       {key: "package", kind: "galaxy", why: true},
	"catalog.lend_dependency":      {key: "dependency", kind: "dependency"},
	"catalog.put_back":             {key: "dependency", kind: "dependency"},
	"catalog.build_template":       {key: "dependency", kind: "dependency"},
	"catalog.build_ready_made":     {key: "name", kind: "template"},
	"catalog.remove_template":      {key: "dependency", kind: "dependency"},
	"settings.change":              {kind: "settings"},
	"health.action":                {key: "recovery", kind: "health"},
	"ludus.trust_certificate":      {kind: "ludus"},
	"ludus.connect":                {kind: "ludus"},
	"ludus.old_server_gone":        {key: "ranges", kind: "ranges_given_up", destroy: true},
	"ludus.set_endpoint":           {kind: "ludus"},
	"assignment.create":            {key: "assignment", kind: "assignment"},
	"assignment.change":            {key: "assignment", kind: "assignment", why: true}, // what changed
	"assignment.remove":            {key: "assignment", kind: "assignment"},
	"campaign.rubric_attach":       {key: "assignment", kind: "assignment"},
	"campaign.portfolio_feedback":  {key: "portfolio", kind: "portfolio"},
	"campaign.portfolio_draft":     {key: "portfolio", kind: "portfolio"},
	"campaign.portfolio_release":   {key: "portfolio", kind: "portfolio"},
	// Approvals.
	"catalog.retire_blueprint": {key: "blueprint", kind: "blueprint"},
	"catalog.retire_course":    {key: "course", kind: "course"},
	"exam.end":                 {key: "sitting", kind: "sitting"},
	"exam.signoff":             {key: "sitting", kind: "sitting", why: true}, // that the person could read the answers
	// AU launches.
	"course.launch": {key: "launch", kind: "launch"},
	// The publisher site: a handoff traded for its lease, and a request for a known launch refused.
	"course.handoff":          {key: "launch", kind: "launch"},
	"course.delivery_refused": {key: "launch", kind: "launch", outcome: audit.Denied},
	// Refusals and reads of the audit itself.
	"access.denied": {key: "route", kind: "route", outcome: audit.Denied},
	"audit.read":    {kind: "audit"},
	// The records exports: each started and each page read, the identity map apart.
	"records.export_results":    {key: "person_id", kind: "person"},
	"records.export_statements": {key: "person_id", kind: "person"},
	"records.export_read":       {key: "export", kind: "export"},
	"records.export_actors":     {key: "person_id", kind: "person"},
	// Who outside reads the records, and the copy to another record store.
	"records.reader_add":    {key: "reader", kind: "reader"},
	"records.reader_remove": {key: "reader", kind: "reader"},
	"records.copy_change":   {kind: "copy"},
	// A Range destroy's request: kept in the transaction that starts it, a later press while it is under
	// way as a retry, and a request refused or failed.
	"range.destroy":         {key: "range", kind: "range", destroy: true},
	"range.destroy_retry":   {key: "range", kind: "range", destroy: true},
	"range.destroy_refused": {key: "range", kind: "range", outcome: audit.Denied},
	"range.destroy_failed":  {key: "range", kind: "range", outcome: audit.Failed, destroy: true},
	// An Admin gave up the Ludus server the Range was on: kept in the transaction that drops Guildhall's record of it.
	"range.server_gone": {key: "range", kind: "range", destroy: true},
}

// reasons is every reason a destroy event may keep.
var reasons = []string{ranges.ReasonOwner, ranges.ReasonInstructor, ranges.ReasonAdmin, ranges.ReasonOwnerLeftQueue,
	ranges.ReasonInstructorLeftQueue, ranges.ReasonAdminLeftQueue,
	ranges.ReasonServerAnswered, ranges.ReasonServerSilent}

// logAudit also serves requests already recorded in their own transaction.
func (s *Server) logAudit(r *http.Request, action, actor string, args ...any) {
	s.log.Info("audit", append([]any{"action", action, "actor", maker(r, actor), "request", requestID(r)}, args...)...)
}

// audit writes the one structured line every change gets, with the request's ID, and keeps the event in the local
// audit when its action is allowlisted. A failure to keep it is logged; the change it describes stands.
func (s *Server) audit(r *http.Request, action, actor string, args ...any) {
	s.logAudit(r, action, actor, args...)
	e, ok := event(r, action, actor, args...)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if err := s.audits.Record(ctx, e); err != nil {
		s.log.Error("audit event not kept", "action", action, "request", requestID(r), "err", diagnosticKind(err))
	}
}

// event is the audit event of an audit line, and whether its action is allowlisted. Only the fields its rule names
// are taken from the line's details.
func event(r *http.Request, action, actor string, args ...any) (audit.Event, bool) {
	ru, ok := allowlist[action]
	if !ok {
		return audit.Event{}, false
	}
	e := audit.Event{Action: action, Principal: bounded(maker(r, actor)), Correlation: requestID(r)}
	target := ru.kind
	if ru.key != "" {
		for i := 0; i+1 < len(args); i += 2 {
			if args[i] == ru.key {
				target = ru.kind + ":" + bounded(fmt.Sprint(args[i+1]))
			}
		}
	}
	outcome := ru.outcome
	if outcome == "" {
		outcome = audit.OK
	}
	for i := 0; i+1 < len(args); i += 2 {
		if v, _ := args[i+1].(string); args[i] == "outcome" && (v == audit.OK || v == audit.Denied || v == audit.Failed) {
			outcome = v
		}
	}
	e.Target, e.Outcome = target, outcome
	for i := 0; ru.why && i+1 < len(args); i += 2 {
		if args[i] == "reason" {
			e.Reason = bounded(fmt.Sprint(args[i+1]))
		}
	}
	for i := 0; ru.destroy && i+1 < len(args); i += 2 {
		switch v := args[i+1]; args[i] {
		case "owner_id":
			e.OwnerID, _ = v.(int64)
		case "ludus_range_id":
			s, _ := v.(string)
			e.LudusRangeID = bounded(s)
		case "reason":
			if s, _ := v.(string); slices.Contains(reasons, s) {
				e.Reason = s
			}
		}
	}
	return e, true
}

// forbid is every 403 for a signed-in person refused a route (their role, or what they may see): an access.denied
// event, then the answer. Refusals with their own event (setup, sign-in, invite, password) answer by themselves.
func (s *Server) forbid(w http.ResponseWriter, r *http.Request, p identity.Person, msg string) {
	s.audit(r, "access.denied", p.Email, "route", r.Pattern)
	fail(w, http.StatusForbidden, msg)
}

// loginActor is who a refused sign-in names: the typed address when it is one, else "invalid-input", so text typed
// in the wrong field (a password, a link) never reaches the log or the audit.
func loginActor(typed string) string {
	if e, ok := identity.ValidEmail(typed); ok {
		return e
	}
	return "invalid-input"
}

// bounded is s as one line of at most 254 bytes of valid UTF-8: an email someone typed can be anything.
func bounded(s string) string {
	s = strings.ToValidUTF8(strings.Map(func(c rune) rune {
		if c < ' ' || c == 0x7f {
			return -1
		}
		return c
	}, s), "")
	for len(s) > 254 {
		s = strings.ToValidUTF8(s[:254], "")
	}
	return s
}

// auditFilter reads what both reads of the audit filter by, and answers what is wrong with it.
func (s *Server) auditFilter(w http.ResponseWriter, r *http.Request) (audit.Filter, bool) {
	q := r.URL.Query()
	f := audit.Filter{Action: q.Get("action"), Principal: strings.ToLower(q.Get("principal")), Target: q.Get("target"),
		Outcome: q.Get("outcome"), Correlation: q.Get("correlation"), Text: q.Get("q")}
	bad := func(msg string) (audit.Filter, bool) { fail(w, http.StatusBadRequest, msg); return f, false }
	for _, v := range []string{f.Action, f.Principal, f.Target, f.Outcome, f.Correlation, f.Text} {
		if len(v) > maxFilter {
			return bad(fmt.Sprintf("a filter is at most %d bytes", maxFilter))
		}
	}
	if f.Outcome != "" && f.Outcome != audit.OK && f.Outcome != audit.Denied && f.Outcome != audit.Failed {
		return bad("outcome is ok, denied or failed")
	}
	for name, t := range map[string]*time.Time{"since": &f.Since, "until": &f.Until} {
		if v := q.Get(name); v != "" {
			at, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return bad(name + " is a time such as 2026-12-18T09:00:00Z")
			}
			*t = at
		}
	}
	names, err := s.audits.Names(r.Context())
	if err != nil {
		s.internal(w, err)
		return f, false
	}
	f.Names = names
	return f, true
}

// auditEvents is the local audit for Admins, filtered. The read is itself recorded.
func (s *Server) auditEvents(w http.ResponseWriter, r *http.Request, p identity.Person) {
	q := r.URL.Query()
	f, ok := s.auditFilter(w, r)
	if !ok {
		return
	}
	f.Limit = 100
	if v := q.Get("before"); v != "" {
		x, err := strconv.ParseInt(v, 10, 64)
		if err != nil || x < 1 {
			fail(w, http.StatusBadRequest, "before is an event ID")
			return
		}
		f.Before = x
	}
	if v := q.Get("limit"); v != "" {
		x, err := strconv.Atoi(v)
		if err != nil || x < 1 || x > audit.MaxPage {
			fail(w, http.StatusBadRequest, fmt.Sprintf("limit is 1 to %d", audit.MaxPage))
			return
		}
		f.Limit = x
	}
	f.Limit++ // one more than the page: whether another page follows
	events, oldest, err := s.audits.List(r.Context(), f)
	f.Limit--
	if err != nil {
		s.internal(w, err)
		return
	}
	more := len(events) > f.Limit
	events = events[:min(len(events), f.Limit)]
	page := api.AuditPage{Events: make([]api.AuditEvent, 0, len(events))}
	for _, e := range events {
		x := api.AuditEvent{ID: e.ID, At: e.At, Action: e.Action, Principal: e.Principal,
			Target: e.Target, Outcome: e.Outcome, Correlation: e.Correlation, OwnerID: e.OwnerID, LudusRangeID: e.LudusRangeID, Reason: e.Reason,
			Who: f.Names["person:"+audit.Person(e.Principal)], What: audit.What(e.Action), To: f.Names.To(e.Target), Why: f.Names.Why(e.Reason)}
		if e.Times > 1 {
			x.Times, x.Last = e.Times, &e.Last
		}
		page.Events = append(page.Events, x)
	}
	if more {
		page.Next = events[len(events)-1].ID
	}
	if !oldest.IsZero() {
		page.Oldest = &oldest
	}
	s.audit(r, "audit.read", p.Email)
	w.Header().Set("Cache-Control", "no-store")
	reply(w, http.StatusOK, page)
}

// auditOverview counts what the same filter finds: over time, and by who, what and how it ended.
func (s *Server) auditOverview(w http.ResponseWriter, r *http.Request, p identity.Person) {
	f, ok := s.auditFilter(w, r)
	if !ok {
		return
	}
	zone := 0
	if v := r.URL.Query().Get("zone"); v != "" {
		x, err := strconv.Atoi(v)
		if err != nil || x < -14*60 || x > 14*60 {
			fail(w, http.StatusBadRequest, "zone is how many minutes your clock is ahead of UTC, from -840 to 840")
			return
		}
		zone = x
	}
	o, err := s.audits.Overview(r.Context(), f, time.Duration(zone)*time.Minute)
	if err != nil {
		s.internal(w, err)
		return
	}
	out := api.AuditOverview{Total: o.Total, Since: o.Since.UTC(), Until: o.Until.UTC(), Step: int(o.Step.Seconds()), Bars: make([]api.AuditBar, 0, len(o.Bars)),
		OtherPeople: o.OtherPeople, Meant: []api.AuditMeant{}}
	for _, b := range o.Bars {
		out.Bars = append(out.Bars, api.AuditBar{At: b.At, OK: b.OK, Denied: b.Denied, Failed: b.Failed})
	}
	named := func(of []audit.Count, name func(string) string) []api.AuditCount {
		all := make([]api.AuditCount, 0, len(of))
		for _, c := range of {
			all = append(all, api.AuditCount{Key: c.Key, Name: name(c.Key), Events: c.Events})
		}
		return all
	}
	out.Outcomes = named(o.Outcomes, func(k string) string { return outcomeNames[k] })
	out.Kinds = named(o.Kinds, func(k string) string { name, _ := audit.KindName(audit.Kind(k)); return name })
	out.People = named(o.People, func(k string) string { return cmp.Or(f.Names["person:"+k], k, "Nobody signed in") })
	for _, m := range o.Meant {
		out.Meant = append(out.Meant, api.AuditMeant(m))
	}
	s.audit(r, "audit.read", p.Email)
	w.Header().Set("Cache-Control", "no-store")
	reply(w, http.StatusOK, out)
}

var outcomeNames = map[string]string{audit.OK: "Done", audit.Denied: "Refused", audit.Failed: "Failed"}
