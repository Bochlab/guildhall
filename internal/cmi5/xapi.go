package cmi5

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Request is one xAPI request of a session's AU: the resource under its endpoint, such as activities/state.
type Request struct {
	Method, Resource, RawQuery string
	Header                     http.Header
	Body                       []byte
}

// Answer is what the AU gets.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte
}

// Refusal is a request the engine does not take, with the HTTP status to answer. Rule is a fixed text that holds
// nothing of the request, so a log or an audit may name it.
type Refusal struct {
	Status int
	Rule   string
}

func (e *Refusal) Error() string { return "refused: " + e.Rule }

func refuse(rule string) error { return &Refusal{http.StatusForbidden, rule} }
func bad(rule string) error    { return &Refusal{http.StatusBadRequest, rule} }

// Serve answers a request of session s's AU: the record store's own answer (lrs.go) to what cmi5 leaves an AU. It may
// write its own statements and its own state documents, and read those, its LaunchData and its learner's preferences;
// everything else is refused.
func (r *Registration) Serve(ctx context.Context, s *Session, req Request) (Answer, error) {
	if !s.Open() {
		return Answer{}, refuse("8.1.2.0-2 the session is over")
	}
	q, err := query(req)
	if err != nil {
		return Answer{}, err
	}
	switch req.Resource {
	case "statements":
		switch {
		case req.Method != "PUT" && req.Method != "POST":
			return Answer{}, refuse("statements by another method")
		case req.Method == "PUT" && !only(q, "statementId"), req.Method == "POST" && len(q) != 0:
			return Answer{}, refuse("a statement write with another query")
		case !isJSON(req.Header.Get("Content-Type")) && !strings.HasPrefix(req.Header.Get("Content-Type"), "multipart/mixed"):
			return Answer{}, refuse("statements that are not JSON")
		}
	case "activities/state":
		if err := r.ownState(s, req.Method, q); err != nil {
			return Answer{}, err
		}
	case "agents/profile":
		switch {
		case !q.Has("agent"):
			return Answer{}, bad("11.0.0.0-1 preferences with no agent")
		case req.Method != "GET":
			return Answer{}, refuse("11.0.0.0-5 preferences written")
		case !only(q, "profileId", "agent") || q.Get("profileId") != "cmi5LearnerPreferences":
			return Answer{}, refuse("an agent profile that is not the learner preferences")
		case !r.isActor(q.Get("agent")):
			return Answer{}, refuse("8.1.3.0-3 preferences of another agent")
		}
	default:
		return Answer{}, refuse("no AU operation")
	}
	a, err := Serve(ctx, Access{Docs: sessionDocs{r.Records, r, s}, Write: func(ctx context.Context, sts []map[string]any, files []File) error {
		if len(sts) > 50 {
			return refuse("a statement list too long")
		}
		return r.record(ctx, s, sts, files, false)
	}}, req)
	switch {
	case err == errStatementID:
		return a, refuse("statementId is not the statement's id")
	case err == nil && req.Resource == "agents/profile":
		s.Preferences = true // also when there are none: a genuine 404 is an answer
	}
	return a, err
}

// sessionDocs is the documents of a session's AU: its own state, and what Guildhall keeps for it to read.
type sessionDocs struct {
	Records
	r *Registration
	s *Session
}

func (d sessionDocs) Document(ctx context.Context, k Key) (*Document, error) {
	switch {
	case k.Resource == "agents/profile" && d.r.Preferences == nil:
		return nil, nil
	case k.Resource == "agents/profile":
		return &Document{Type: "application/json", Content: d.r.Preferences}, nil
	case k.ID == "LMS.LaunchData":
		b, err := json.Marshal(d.r.launchData(d.s))
		return &Document{Type: "application/json", Content: b}, err
	}
	return d.Records.Document(ctx, k)
}

func (d sessionDocs) PutDocument(ctx context.Context, k Key, n *Document) error {
	was, err := d.Records.Document(ctx, k)
	if err != nil {
		return err
	}
	u := d.r.Used
	cost := func(o *Document, sign int64) (int64, int64) {
		if o == nil {
			return 0, 0
		}
		return sign, sign * int64(len(o.Content)+len(o.Type)+len(k.Activity)+len(k.Agent)+len(k.ID))
	}
	n0, b0 := cost(was, -1)
	n1, b1 := cost(n, 1)
	if err := cmp.Or(take(&u.Documents, n0+n1, MaxDocuments, "5,000 documents"), take(&u.DocumentBytes, b0+b1, MaxDocumentBytes, "50 MB of documents")); err != nil {
		return err
	}
	d.r.Used = u
	return d.Records.PutDocument(ctx, k, n)
}

func (d sessionDocs) Documents(ctx context.Context, k Key, since time.Time) ([]string, error) {
	ids, err := d.Records.Documents(ctx, k, since)
	return append([]string{"LMS.LaunchData"}, ids...), err
}

func answer(status int, body []byte) Answer {
	h := http.Header{}
	h.Set("X-Experience-API-Version", "1.0.3")
	if body != nil {
		h.Set("Content-Type", "application/json")
	}
	return Answer{status, h, body}
}

func document(d *Document) Answer {
	a := answer(http.StatusOK, d.Content)
	a.Header.Set("Content-Type", d.Type)
	a.Header.Set("ETag", etag(d))
	if !d.Updated.IsZero() {
		a.Header.Set("Last-Modified", d.Updated.UTC().Format(http.TimeFormat))
	}
	return a
}

// only is whether q holds exactly keys.
func only(q url.Values, keys ...string) bool {
	return len(q) == len(keys) && !slices.ContainsFunc(keys, func(k string) bool { return !q.Has(k) })
}

func (r *Registration) isActor(raw string) bool {
	var a any
	return StrictJSON([]byte(raw), &a) == nil && reflect.DeepEqual(a, plain(r.Actor))
}

// StateKey is where the state document id of AU au is, as its own page names it.
func (r *Registration) StateKey(au int, id string) Key {
	return Key{Resource: "activities/state", Activity: r.Course.AUs[au].ID, Agent: identifier(r.Actor), Registration: r.Code, ID: id}
}

// OwnStateID is the state document in which Guildhall keeps what a person did in an AU it made itself: answers, attempts and
// cards. It is written with Records alone, never by a page.
const OwnStateID = "https://guildhall.invalid/cmi5/state/au"

// ownState refuses a state request that is not of the session's AU, in its registration.
func (r *Registration) ownState(s *Session, method string, q url.Values) error {
	id := q.Get("stateId")
	list := !q.Has("stateId") && method == "GET"
	switch {
	case !slices.Contains([]string{"GET", "PUT", "POST", "DELETE"}, method):
		return refuse("state by another method")
	case list && !only(q, "activityId", "agent", "registration"),
		!list && (id == "" || !only(q, "stateId", "activityId", "agent", "registration")):
		return refuse("a state request that is not of the AU's documents")
	case q.Get("activityId") != r.Course.AUs[s.AU].ID:
		return refuse("8.1.5.0-6 state of another activity")
	case q.Get("registration") != r.Code:
		return refuse("8.1.4.0-3 state of another registration")
	case !r.isActor(q.Get("agent")):
		return refuse("8.1.3.0-3 state of another agent")
	case id == "LMS.LaunchData" && method != "GET":
		return refuse("10.2.1.0-5 LaunchData written")
	case id == OwnStateID && method != "GET":
		return refuse("Guildhall's own state written")
	case s.Mode == Review && method != "GET":
		// A Review reads the registration as its Normal launches left it.
		return refuse("state written in Review")
	}
	return nil
}

func tags(h string) []string {
	var out []string
	for _, t := range strings.Split(h, ",") {
		out = append(out, strings.TrimPrefix(strings.TrimSpace(t), "W/"))
	}
	return out
}

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && mt == "application/json"
}

// Template is the context template of the session: what every statement of it carries (10.2.1).
func (r *Registration) Template(s *Session) map[string]any {
	return map[string]any{"contextActivities": map[string]any{"grouping": []any{map[string]any{"id": r.Course.AUs[s.AU].Publisher}}},
		"extensions": map[string]any{SessionID: s.ID}}
}

// launchData is the session's LMS.LaunchData (section 10).
func (r *Registration) launchData(s *Session) map[string]any {
	a := r.Course.AUs[s.AU]
	d := map[string]any{"contextTemplate": r.Template(s), "launchMode": s.Mode, "moveOn": a.MoveOn}
	if a.Mastery != nil {
		d["masteryScore"] = *a.Mastery
	}
	if a.Parameters != "" {
		d["launchParameters"] = a.Parameters
	}
	if a.Entitlement != "" {
		d["entitlementKey"] = map[string]any{"courseStructure": a.Entitlement}
	}
	if s.ReturnURL != "" {
		d["returnURL"] = s.ReturnURL
	}
	return d
}

// Record takes statements of session s's AU, all or none, and what follows of them: the session's state, the AU's
// moveOn, and satisfied for its blocks and the course. A statement stored before, exactly as it is, changes nothing;
// another one under a stored ID is refused with 409 (xAPI 4.1.1).
func (r *Registration) Record(ctx context.Context, s *Session, sts ...map[string]any) error {
	return r.record(ctx, s, sts, nil, false)
}

// record is Record; own is for a statement Guildhall made itself, for an AU it plays (Report): it may name what is
// Guildhall's, and is stored however full the registration is, as a grade must be.
func (r *Registration) record(ctx context.Context, s *Session, sts []map[string]any, files []File, own bool) error {
	if !s.Open() {
		return refuse("8.1.2.0-2 the session is over")
	}
	if len(sts)+len(files) == 0 {
		return nil // some AUs flush an empty queue
	}
	if !s.Preferences {
		return refuse("11.0.0.0-3 the learner preferences not read yet")
	}
	for _, st := range sts {
		if id, _ := plain(st["id"]).(string); !uuidRE.MatchString(id) {
			return refuse("9.1.0.0-1 a statement without a UUID")
		}
	}
	// Judged on copies, so a refused list leaves nothing behind.
	next, p := *s, r.AUs[s.AU]
	fresh, err := r.judge(ctx, sts, files, func(st map[string]any) error {
		if err := r.check(&next, &p, st); err != nil {
			return err
		}
		if !own && r.claims(r.Course.AUs[s.AU], st) {
			return refuse("an ID under guildhall.invalid that is not the AU's")
		}
		return nil
	})
	if err != nil || len(fresh) == 0 {
		return err
	}
	if !own {
		if err := r.room(fresh); err != nil {
			return err
		}
	}
	next.Last = now()
	*s = next
	r.AUs[s.AU] = p
	if s.Terminated && r.Live == s {
		r.Live = nil
	}
	if err := r.keep(ctx, fresh, Statement{Session: s.ID, AU: s.AU}); err != nil {
		return err
	}
	return r.satisfy(ctx, s.AU, s.ID)
}

// arrived is a statement that may be stored, with the attachments that came for it.
type arrived struct {
	st    map[string]any
	files []File
}

// judge is those of sts to store: each a statement by xAPI, and taken by allow. One stored before exactly as it is
// falls out, and another under a stored ID is refused with 409. A statement without an ID gets one, as sts shows.
func (r *Registration) judge(ctx context.Context, sts []map[string]any, files []File, allow func(map[string]any) error) ([]arrived, error) {
	seen, used := map[string]bool{}, map[string]bool{}
	var fresh []arrived
	for _, in := range sts {
		if _, has := in["id"]; !has {
			in["id"] = UUID()
		}
		st, _ := plain(in).(map[string]any)
		id, _ := st["id"].(string)
		if !uuidRE.MatchString(id) {
			return nil, bad("a statement id that is no UUID")
		}
		id = strings.ToLower(id)
		lists(st)
		if seen[id] {
			return nil, bad("a statement ID twice")
		}
		seen[id] = true
		was, err := r.Records.Statement(ctx, id)
		if err != nil {
			return nil, err
		}
		if was != nil && !same(was, st) {
			return nil, &Refusal{http.StatusConflict, "another statement under a stored ID"}
		}
		if was == nil {
			if err := allow(st); err != nil { // first, as cmi5's rules say more than that xAPI's are broken
				return nil, err
			}
			if err := Validate(st); err != nil {
				return nil, err
			}
		}
		own, err := attached(st, files)
		if err != nil {
			return nil, err
		}
		for _, f := range own {
			used[f.SHA2] = true
		}
		if was == nil {
			fresh = append(fresh, arrived{st, own})
		}
	}
	for _, f := range files {
		if !used[f.SHA2] {
			return nil, bad("an attachment that no statement names")
		}
	}
	return fresh, nil
}

// keep stores what judge let through, filed as in.
func (r *Registration) keep(ctx context.Context, fresh []arrived, in Statement) error {
	for _, a := range fresh {
		in.ID, in.Files = strings.ToLower(a.st["id"].(string)), a.files
		in.Verb = a.st["verb"].(map[string]any)["id"].(string)
		if err := r.file(ctx, a.st, in); err != nil {
			return err
		}
	}
	return nil
}

// same is whether the stored body was is statement st, but for what the store added.
func same(was []byte, st map[string]any) bool {
	var a map[string]any
	if StrictJSON(was, &a) != nil {
		return false
	}
	b := maps.Clone(st)
	for _, k := range []string{"stored", "authority", "version"} {
		delete(a, k)
		delete(b, k)
	}
	return reflect.DeepEqual(a, b)
}

var (
	uuidRE     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	utcRE      = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|\+00(:?00)?)$`)
	durationRE = regexp.MustCompile(strings.ReplaceAll(`^P(#W|(#Y)?(#M)?(#D)?(T(#H)?(#M)?(#S)?)?)$`, "#", `\d+(\.\d+)?`))

	// definedVerbs are the verbs an AU sends as cmi5 defined statements (9.3); lmsVerbs those no AU may send.
	definedVerbs = []string{VerbInitialized, VerbCompleted, VerbPassed, VerbFailed, VerbTerminated}
	lmsVerbs     = []string{VerbLaunched, VerbAbandoned, VerbWaived, VerbSatisfied, adl + "voided"}
	// statementKeys are the properties an AU may set: not authority or stored.
	statementKeys = []string{"id", "actor", "verb", "object", "result", "context", "timestamp", "version", "attachments"}
)

func isDuration(s string) bool {
	return len(s) > 2 && !strings.HasSuffix(s, "T") && durationRE.MatchString(s)
}

// check judges one new statement of session s, whose AU is as far as p, and moves both on.
func (r *Registration) check(s *Session, p *AUProgress, st map[string]any) error {
	au := r.Course.AUs[s.AU]
	for k := range st {
		if !slices.Contains(statementKeys, k) {
			return refuse("a statement property not allowed")
		}
	}
	if t, _ := st["timestamp"].(string); !utcRE.MatchString(t) {
		return refuse("9.7.0.0-2 a timestamp missing or not UTC")
	}
	if !reflect.DeepEqual(st["actor"], plain(r.Actor)) {
		return refuse("8.1.3.0-3 another actor")
	}
	verbObj, _ := st["verb"].(map[string]any)
	verb, _ := verbObj["id"].(string)
	if slices.Contains(lmsVerbs, verb) {
		return refuse("a verb only the LMS sends")
	}
	obj, _ := st["object"].(map[string]any)
	oid, _ := obj["id"].(string)
	if ot, has := obj["objectType"]; oid == "" || has && ot != "Activity" {
		return refuse("9.4.0.0-1 an object that is no activity")
	}
	ctx, _ := st["context"].(map[string]any)
	if ctx == nil || ctx["registration"] != r.Code {
		return refuse("9.6.1.0-1 another registration")
	}
	cats, err := r.checkContext(s, ctx)
	if err != nil {
		return err
	}
	if s.Terminated {
		return refuse("9.3.0.0-5 a statement after terminated")
	}
	if !s.Initialized && verb != VerbInitialized {
		return refuse("9.3.0.0-4 a statement before initialized")
	}
	if !slices.Contains(cats, Category) {
		// A cmi5 allowed statement (9.3): about something of the AU's own, such as a slide, never a unit of the Course.
		switch {
		case slices.Contains(cats, MoveOnCategory):
			return refuse("9.6.2.2-2 the moveOn category without the cmi5 category")
		case slices.Contains(definedVerbs, verb) && oid == au.ID:
			return refuse("9.6.2.1-1 a defined verb on the AU without the cmi5 category")
		case !s.Initialized:
			return refuse("9.3.0.0-4 a statement before initialized")
		case r.foreign(s, oid, true):
			return refuse("a statement about another unit of the Course")
		}
		return nil
	}
	return r.checkDefined(s, p, au, verb, obj, st, slices.Contains(cats, MoveOnCategory))
}

// checkContext checks a statement's context against the session's template (10.2.1) and that it names no other unit;
// it returns its categories.
func (r *Registration) checkContext(s *Session, ctx map[string]any) ([]string, error) {
	ext, _ := ctx["extensions"].(map[string]any)
	if ext[SessionID] != s.ID {
		return nil, refuse("9.6.3.1-4 another session")
	}
	ca, _ := ctx["contextActivities"].(map[string]any)
	var cats []string
	grouped := false
	for k, v := range ca {
		list, _ := v.([]any)
		for _, x := range list {
			a, _ := x.(map[string]any)
			id, _ := a["id"].(string)
			switch {
			case r.foreign(s, id, false):
				return nil, refuse("another unit in the context")
			case k == "category":
				cats = append(cats, id)
			case k == "grouping" && id == r.Course.AUs[s.AU].Publisher:
				grouped = true
			}
		}
	}
	if !grouped {
		return nil, refuse("10.2.1.0-6 not grouped under the AU's publisher ID")
	}
	return cats, nil
}

// Ours is whether iri is under guildhall.invalid, the host of every ID Guildhall makes, however it is written: whatever its
// scheme, case, port or user, and percent-encoded or not.
func Ours(iri string) bool {
	_, rest, _ := strings.Cut(iri, ":")
	rest = strings.TrimLeft(rest, `/\`)
	if i := strings.IndexAny(rest, `/\?#`); i >= 0 {
		rest = rest[:i]
	}
	host, _, _ := strings.Cut(rest[strings.LastIndex(rest, "@")+1:], ":")
	if h, err := url.PathUnescape(host); err == nil {
		host = h
	}
	return strings.EqualFold(strings.TrimSuffix(host, "."), "guildhall.invalid")
}

// under is whether id is something of the AU's own, below its activity ID and not out of it again by a dot segment.
func (a AU) under(id string) bool {
	rest, ok := strings.CutPrefix(id, a.ID+"/")
	if s, err := url.PathUnescape(rest); err == nil {
		rest = s
	}
	return ok && !slices.ContainsFunc(strings.FieldsFunc(rest, func(c rune) bool { return strings.ContainsRune(`/\?#`, c) }),
		func(s string) bool { return s == "." || s == ".." })
}

// claims is whether v, a statement of au or a part of one, names anything of Guildhall's (Ours) but the AU itself and its
// learner, wherever a reader could take it for Guildhall's word: an activity, a verb, a type, a link, an extension or
// another person's account. What an extension holds and what a learner typed are the AU's own to say.
func (r *Registration) claims(au AU, v any) bool {
	switch v := v.(type) {
	case []any:
		return slices.ContainsFunc(v, func(x any) bool { return r.claims(au, x) })
	case map[string]any:
		for k, x := range v {
			switch k {
			case "extensions":
				m, _ := x.(map[string]any)
				for k := range m {
					if Ours(k) {
						return true
					}
				}
				continue
			case "account":
				if reflect.DeepEqual(x, plain(r.Actor["account"])) {
					continue
				}
			case "id", "type", "moreInfo", "usageType", "fileUrl", "homePage", "openid", "mbox":
				if id, _ := x.(string); Ours(id) && id != au.ID && id != au.Publisher && !au.under(id) {
					return true
				}
			}
			if r.claims(au, x) {
				return true
			}
		}
	}
	return false
}

// foreign is whether id is the publisher's of another AU of any of the Course's versions or, as an object, of the course
// or a block or of something of another AU's.
func (r *Registration) foreign(s *Session, id string, object bool) bool {
	au := r.Course.AUs[s.AU]
	other := func(pub string, isAU bool) bool {
		if pub == au.Publisher {
			return object && id == pub
		}
		return id == pub && (isAU || object) || object && isAU && strings.HasPrefix(id, pub+"/")
	}
	if other(r.Course.Publisher, false) || slices.ContainsFunc(r.Course.blocks, func(b string) bool { return other(b, false) }) ||
		slices.ContainsFunc(r.Course.AUs, func(a AU) bool { return other(a.Publisher, true) }) {
		return true
	}
	for pub, isAU := range r.Course.Foreign {
		if other(pub, isAU) {
			return true
		}
	}
	return false
}

// checkDefined judges a cmi5 defined statement (9.3 to 9.6) and moves the session and the AU on.
func (r *Registration) checkDefined(s *Session, p *AUProgress, au AU, verb string, obj, st map[string]any, moveOn bool) error {
	if !slices.Contains(definedVerbs, verb) {
		return refuse("9.3.0.0-1 the cmi5 category on a verb cmi5 does not define")
	}
	if obj["id"] != au.ID {
		return refuse("8.1.5.0-6 a defined statement not about the AU")
	}
	for k := range obj {
		if k != "id" && k != "objectType" {
			return refuse("a defined statement that describes the AU")
		}
	}
	res, _ := st["result"].(map[string]any)
	judges := verb == VerbCompleted || verb == VerbPassed || verb == VerbFailed
	completion, hasCompletion := res["completion"]
	success, hasSuccess := res["success"]
	score, hasScore := res["score"].(map[string]any)
	switch {
	case judges && s.Mode != Normal:
		return refuse("10.2.2.0-3 a result in " + s.Mode)
	case judges != moveOn:
		return refuse("9.6.2.2-1 the moveOn category is on completed, passed and failed only")
	case hasCompletion != (verb == VerbCompleted) || hasCompletion && completion != true:
		return refuse("9.5.3.0-1 completion is true on completed only")
	case hasSuccess != (verb == VerbPassed || verb == VerbFailed) || hasSuccess && success != (verb == VerbPassed):
		return refuse("9.5.2.0-1 success is true on passed and false on failed only")
	case hasScore && !hasSuccess:
		return refuse("9.5.1.0-2 a score on another verb than passed or failed")
	}
	if verb != VerbInitialized && res["duration"] == nil {
		return refuse("9.5.4.1-1 no duration")
	}
	if hasScore {
		if err := checkScore(au, verb, score, st); err != nil {
			return err
		}
	}
	// Each at most once in a session, completed and passed once in a registration, and nothing failed after a pass.
	switch verb {
	case VerbInitialized:
		if s.Initialized {
			return refuse("9.3.0.0-2 initialized twice")
		}
		s.Initialized = true
	case VerbCompleted:
		switch {
		case s.Completed:
			return refuse("9.3.0.0-2 completed twice")
		case p.Completed:
			return refuse("9.3.0.0-6 completed earlier in the registration")
		}
		s.Completed, p.Completed = true, true
	case VerbPassed, VerbFailed:
		switch {
		case s.Passed && verb == VerbPassed || s.Failed && verb == VerbFailed:
			return refuse("9.3.0.0-2 passed or failed twice")
		case s.Passed || s.Failed:
			return refuse("9.3.0.0-3 both passed and failed")
		case p.Passed && verb == VerbPassed:
			return refuse("9.3.0.0-7 passed earlier in the registration")
		case p.Passed:
			return refuse("9.3.0.0-8 failed after a pass in the registration")
		}
		s.Passed, s.Failed = verb == VerbPassed, verb == VerbFailed
		p.Passed = p.Passed || s.Passed
	case VerbTerminated:
		s.Terminated = true
	}
	return nil
}

// checkScore checks a passed or failed statement's score, and against the AU's masteryScore, 0 included.
func checkScore(au AU, verb string, score, st map[string]any) error {
	if score["raw"] != nil && (score["min"] == nil || score["max"] == nil) {
		return refuse("9.5.1.0-3 a raw score without its min and max")
	}
	if au.Mastery == nil {
		return nil
	}
	ext, _ := st["context"].(map[string]any)["extensions"].(map[string]any)
	if m, ok := number(ext[MasteryScore]); !ok || m != *au.Mastery {
		return refuse("9.6.3.2-2 the masteryScore missing or another")
	}
	scaled, hasScaled := number(score["scaled"])
	switch {
	case hasScaled && verb == VerbPassed && scaled < *au.Mastery:
		return refuse("9.3.4.0-2 passed under the masteryScore")
	case hasScaled && verb == VerbFailed && scaled >= *au.Mastery:
		return refuse("9.3.6.0-1 failed at or over the masteryScore")
	}
	return nil
}

func verbName(verb string) string { return verb[strings.LastIndex(verb, "/")+1:] }

// plain is v as StrictJSON reads it back, so values made here and values read compare.
func plain(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	if StrictJSON(b, &out) != nil {
		return nil
	}
	return out
}

// StrictJSON decodes exactly one JSON value into v, numbers kept as written: no duplicate key in any object (two
// readers could take different ones), nothing after it, at most 64 levels deep.
func StrictJSON(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := walkJSON(dec, 0); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("trailing data")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(v); err != nil {
		return errors.New("not JSON")
	}
	return nil
}

// walkJSON reads one JSON value, refusing a key twice in one object and more than 64 levels.
func walkJSON(dec *json.Decoder, depth int) error {
	if depth > 64 {
		return errors.New("too deep")
	}
	tok, err := dec.Token()
	if err != nil {
		return errors.New("not JSON")
	}
	switch tok {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return errors.New("not JSON")
			}
			key, _ := k.(string)
			if seen[key] {
				return errors.New("a key twice")
			}
			seen[key] = true
			if err := walkJSON(dec, depth+1); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for dec.More() {
			if err := walkJSON(dec, depth+1); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	if _, err := dec.Token(); err != nil { // the closing delimiter
		return errors.New("not JSON")
	}
	return nil
}
