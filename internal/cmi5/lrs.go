package cmi5

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The record store's side of xAPI 1.0.3: one path for every credential, an activity's session among them. What a
// credential may do is its Access; the rules of the resources are here.

// Access is what one credential reaches of the record store. A part it does not have is refused.
type Access struct {
	Write func(ctx context.Context, sts []map[string]any, files []File) error
	Docs  Documents
	Read  Statements
	Base  string // the path of its endpoint, for more links
}

// Documents keeps the state, agent profile and activity profile documents.
type Documents interface {
	// Document is the one under k; nil when there is none. PutDocument with nil deletes it.
	Document(ctx context.Context, k Key) (*Document, error)
	PutDocument(ctx context.Context, k Key, d *Document) error
	// Documents is the IDs under k, its own ID aside, of those changed after since.
	Documents(ctx context.Context, k Key, since time.Time) ([]string, error)
}

// Key names a document: the resource it is of, and there an activity, an agent (as identifier gives it), a registration
// and its own ID, each empty where the resource or the request has none.
type Key struct{ Resource, Activity, Agent, Registration, ID string }

// Statements reads the statements a credential reaches; what is outside its reach is as if it were not there.
type Statements interface {
	// Find is the statements q asks for in its order, at most q.Limit. ErrCursor when q.After is none of them.
	Find(ctx context.Context, q Query) ([][]byte, error)
	// Files is the attachments kept of the statements ids.
	Files(ctx context.Context, ids []string) ([]File, error)
	// Through is a moment up to which every statement stored can be found already: none stored at it or before comes
	// later, so a reader that asks since then misses none.
	Through() time.Time
}

// Query is a statements request; the zero value of a field asks nothing.
type Query struct {
	ID                               string
	Voided                           bool   // the voided ones, not the others
	Agent, Activity                  string // the Value of a Term
	Verb, Registration               string
	RelatedAgents, RelatedActivities bool
	Defined                          bool // only those that define an activity
	Since, Until                     time.Time
	Ascending                        bool
	After                            string // the ID of the last statement of the page before
	Limit                            int
}

// File is an attachment's content.
type File struct {
	SHA2, Type string
	Content    []byte
}

func size(files []File) (n int64) {
	for _, f := range files {
		n += int64(len(f.Content))
	}
	return n
}

// ErrCursor is a more link that does not go on from a statement its credential reaches.
var ErrCursor = errors.New("no such cursor")

const (
	// PageSize is the most statements one answer holds, and filesPage with their attachments.
	PageSize  = 100
	filesPage = 10
)

// What the activities of one registration may keep over all its launches, so that no package and nobody with a launch's
// token fills the disk. Past it a request is answered 413. A statement every five seconds for 100 hours is 72,000 of
// them and, at 1 KB and eight terms each, 240 MB: more than a person does in a Course version. 5,000 documents are 50 for
// each AU of a Course of 100, where a package keeps a bookmark and its own state, seldom over 64 KB. A request's body
// (1 MB) bounds each alone.
const (
	MaxStatements     = 100_000
	MaxStatementBytes = 256 << 20 // with termBytes for each term
	MaxAttached       = 20 << 20
	MaxDocuments      = 5_000
	MaxDocumentBytes  = 50 << 20
	termBytes         = 300 // what the store keeps for a Term with its indexes: 1 MB of short activity IDs is 70,000 of them
)

// Used is what a registration's activities keep of that. Statements Guildhall makes itself are not in it and never refused.
type Used struct {
	Statements     int64 `json:"statements,omitempty"`
	StatementBytes int64 `json:"statementBytes,omitempty"`
	Attached       int64 `json:"attached,omitempty"`
	Documents      int64 `json:"documents,omitempty"`
	DocumentBytes  int64 `json:"documentBytes,omitempty"`
}

// take adds n to used, unless that goes past most: less is always taken.
func take(used *int64, n, most int64, what string) error {
	if n > 0 && *used+n > most {
		return &Refusal{http.StatusRequestEntityTooLarge, "more than the " + what + " a registration may keep"}
	}
	*used += n
	return nil
}

// room takes the room the statements fresh need, or none of it.
func (r *Registration) room(fresh []arrived) error {
	u, n := r.Used, int64(0)
	var files int64
	for _, a := range fresh {
		b, err := json.Marshal(a.st)
		if err != nil {
			return err
		}
		n += int64(len(b) + termBytes*len(terms(a.st)))
		files += size(a.files)
	}
	if err := cmp.Or(take(&u.Statements, int64(len(fresh)), MaxStatements, "100,000 statements"),
		take(&u.StatementBytes, n, MaxStatementBytes, "256 MB of statements"),
		take(&u.Attached, files, MaxAttached, "20 MB of attachments")); err != nil {
		return err
	}
	r.Used = u
	return nil
}

// Plain is req without the alternate request syntax (xAPI communication 1.3): a form posted with ?method= is the
// request it holds.
func Plain(req Request) (Request, error) {
	q, err := url.ParseQuery(req.RawQuery)
	if err != nil || !q.Has("method") {
		return req, nil // a malformed query is refused as any other
	}
	if req.Method != "POST" || len(q) != 1 || len(q["method"]) != 1 {
		return req, bad("the alternate syntax not posted, or with another query")
	}
	form, err := url.ParseQuery(string(req.Body))
	if err != nil {
		return req, bad("the alternate syntax without a form")
	}
	out := Request{Method: q.Get("method"), Resource: req.Resource, Header: req.Header.Clone(), Body: []byte(form.Get("content"))}
	out.Header.Del("Content-Type")
	if form.Has("content") {
		out.Header.Set("Content-Type", "application/json")
	}
	form.Del("content")
	for _, k := range []string{"Authorization", "X-Experience-API-Version", "Content-Type", "Content-Length", "If-Match", "If-None-Match", "Accept-Language"} {
		if form.Has(k) {
			out.Header.Set(k, form.Get(k))
			form.Del(k)
		}
	}
	out.RawQuery = form.Encode()
	return out, nil
}

// query checks what every request needs, and reads its query.
func query(req Request) (url.Values, error) {
	if !versionRE.MatchString(req.Header.Get("X-Experience-API-Version")) {
		return nil, bad("no xAPI version")
	}
	q, err := url.ParseQuery(req.RawQuery)
	if err != nil {
		return nil, bad("a malformed query")
	}
	for _, v := range q {
		if len(v) != 1 || strings.Contains(v[0], "\x00") {
			return nil, bad("a query key repeated, or with no text")
		}
	}
	return q, nil
}

// Serve answers req with what a reaches.
func Serve(ctx context.Context, a Access, req Request) (Answer, error) {
	if req.Method == "HEAD" {
		req.Method = "GET" // whoever writes the answer leaves its body out
	}
	if req.Resource == "about" {
		if req.Method != "GET" {
			return Answer{}, notAllowed
		}
		return answer(http.StatusOK, []byte(`{"version":["1.0.0","1.0.1","1.0.2","1.0.3"]}`)), nil
	}
	q, err := query(req)
	switch req.Resource {
	case "statements":
		if req.Method == "GET" {
			return a.find(ctx, req, q, err)
		}
		if err == nil && a.Write == nil {
			err = refuse("a credential that only reads")
		}
		if err != nil {
			return Answer{}, err
		}
		return a.write(ctx, req, q)
	case "activities/state", "agents/profile", "activities/profile":
		if err == nil && a.Docs == nil {
			err = refuse("a credential without documents")
		}
		if err != nil {
			return Answer{}, err
		}
		return a.documents(ctx, req, q)
	case "agents", "activities":
		switch {
		case err != nil:
			return Answer{}, err
		case a.Read == nil:
			return Answer{}, refuse("a credential that does not read")
		case req.Method != "GET":
			return Answer{}, notAllowed
		case req.Resource == "agents":
			return person(q)
		}
		return a.activity(ctx, q)
	}
	return Answer{}, &Refusal{http.StatusNotFound, "no such resource"}
}

var notAllowed = &Refusal{http.StatusMethodNotAllowed, "a method the resource does not take"}

// among is whether q holds nothing but keys.
func among(q url.Values, keys ...string) bool {
	for k := range q {
		if !slices.Contains(keys, k) {
			return false
		}
	}
	return true
}

// agentOf reads the agent or identified group a query names.
func agentOf(raw string) (map[string]any, error) {
	var v any
	if StrictJSON([]byte(raw), &v) != nil {
		return nil, bad("an agent that is not JSON")
	}
	c := &checker{}
	c.actor(v)
	m, _ := v.(map[string]any)
	if c.rule != "" || identifier(m) == "" {
		return nil, bad("an agent that identifies nobody")
	}
	return m, nil
}

func person(q url.Values) (Answer, error) {
	if !only(q, "agent") {
		return Answer{}, bad("agents asked with no agent, or more")
	}
	a, err := agentOf(q.Get("agent"))
	if err != nil {
		return Answer{}, err
	}
	p := map[string]any{"objectType": "Person"}
	for _, k := range append([]string{"name"}, identifiers...) {
		if v, has := a[k]; has {
			p[k] = []any{v}
		}
	}
	b, err := json.Marshal(p)
	return answer(http.StatusOK, b), err
}

// activity answers the activity with what the last statements about it that define it say, the newest word first.
func (a Access) activity(ctx context.Context, q url.Values) (Answer, error) {
	id := q.Get("activityId")
	if !only(q, "activityId") || !iriRE.MatchString(id) {
		return Answer{}, bad("activities asked with no activityId, or more")
	}
	bodies, err := a.Read.Find(ctx, Query{Activity: digest(activityTerm(id)), Defined: true, Limit: PageSize})
	if err != nil {
		return Answer{}, err
	}
	out := map[string]any{"objectType": "Activity", "id": id}
	def := map[string]any{}
	for _, b := range bodies {
		var st map[string]any
		if err := StrictJSON(b, &st); err != nil {
			return Answer{}, err
		}
		o, _ := st["object"].(map[string]any)
		d, _ := o["definition"].(map[string]any)
		if o["id"] != id {
			continue
		}
		out["definition"] = def
		for k, v := range d {
			was, _ := def[k].(map[string]any)
			add, _ := v.(map[string]any)
			if was == nil {
				def[k] = v
			} else {
				for k, v := range add {
					if _, has := was[k]; !has {
						was[k] = v
					}
				}
			}
		}
	}
	b, err := json.Marshal(out)
	return answer(http.StatusOK, b), err
}

var errStatementID = bad("statementId is not the statement's id")

// write takes the statements of a PUT or POST.
func (a Access) write(ctx context.Context, req Request, q url.Values) (Answer, error) {
	put := req.Method == "PUT"
	switch {
	case !put && req.Method != "POST":
		return Answer{}, notAllowed
	case put && !(only(q, "statementId") && uuidRE.MatchString(q.Get("statementId"))), !put && len(q) != 0:
		return Answer{}, bad("a statement write with another query")
	}
	body, files, err := parts(req)
	if err != nil {
		return Answer{}, err
	}
	var v any
	if err := StrictJSON(body, &v); err != nil {
		return Answer{}, bad("statements not strict JSON")
	}
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	} else if put {
		return Answer{}, bad("a list of statements put")
	}
	sts, ids := []map[string]any{}, []string{}
	for _, x := range list {
		st, ok := x.(map[string]any)
		if !ok {
			return Answer{}, bad("a statement that is no object")
		}
		if _, has := st["id"]; put && !has {
			st["id"] = q.Get("statementId")
		}
		if id, _ := st["id"].(string); put && !strings.EqualFold(id, q.Get("statementId")) {
			return Answer{}, errStatementID
		}
		sts = append(sts, st)
	}
	if err := a.Write(ctx, sts, files); err != nil {
		return Answer{}, err
	}
	if put {
		return answer(http.StatusNoContent, nil), nil
	}
	for _, st := range sts {
		ids = append(ids, st["id"].(string))
	}
	b, err := json.Marshal(ids)
	return answer(http.StatusOK, b), err
}

// parts is a statement write's JSON and the attachments sent with it (xAPI communication 1.5.2).
func parts(req Request) ([]byte, []File, error) {
	mt, p, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err == nil && mt == "application/json" {
		return req.Body, nil, nil
	}
	if err != nil || mt != "multipart/mixed" || p["boundary"] == "" {
		return nil, nil, bad("statements that are not JSON")
	}
	r := multipart.NewReader(bytes.NewReader(req.Body), p["boundary"])
	var body []byte
	var files []File
	for n := 0; ; n++ {
		part, err := r.NextRawPart()
		if err == io.EOF && n > 0 {
			return body, files, nil
		}
		if err != nil {
			return nil, nil, bad("a malformed multipart body")
		}
		b, err := io.ReadAll(part)
		switch hash := part.Header.Get("X-Experience-API-Hash"); {
		case err != nil:
			return nil, nil, bad("a malformed multipart body")
		case n == 0 && !isJSON(part.Header.Get("Content-Type")):
			return nil, nil, bad("a first part that is not JSON")
		case n == 0:
			body = b
		case part.Header.Get("Content-Transfer-Encoding") != "binary" || !hashes(hash, b):
			return nil, nil, bad("an attachment that is not binary, or not of its hash")
		default:
			files = append(files, File{strings.ToLower(hash), part.Header.Get("Content-Type"), b})
		}
	}
}

// hashes is whether sum is a SHA-2 of b, by its length.
func hashes(sum string, b []byte) bool {
	var h []byte
	switch len(sum) {
	case 56:
		s := sha256.Sum224(b)
		h = s[:]
	case 64:
		s := sha256.Sum256(b)
		h = s[:]
	case 96:
		s := sha512.Sum384(b)
		h = s[:]
	case 128:
		s := sha512.Sum512(b)
		h = s[:]
	}
	return h != nil && strings.EqualFold(sum, hex.EncodeToString(h))
}

// attached is the files st names, each once. A file it names must have come with it or have a URL.
func attached(st map[string]any, files []File) ([]File, error) {
	var out []File
	of := func(st map[string]any) error {
		l, _ := st["attachments"].([]any)
		for _, x := range l {
			m, _ := x.(map[string]any)
			sha, _ := m["sha2"].(string)
			i := slices.IndexFunc(files, func(f File) bool { return strings.EqualFold(f.SHA2, sha) })
			sig := m["usageType"] == "http://adlnet.gov/expapi/attachments/signature"
			switch {
			case i < 0 && (sig || m["fileUrl"] == nil):
				return bad("an attachment that did not come with its statement")
			case i < 0:
				continue
			case sig && (m["contentType"] != "application/octet-stream" || !signed(st, files[i].Content)):
				return bad("a signature that is not one of its statement")
			}
			if !slices.ContainsFunc(out, func(f File) bool { return f.SHA2 == files[i].SHA2 }) {
				out = append(out, files[i])
			}
		}
		return nil
	}
	if err := of(st); err != nil {
		return nil, err
	}
	if o, _ := st["object"].(map[string]any); o["objectType"] == "SubStatement" {
		return out, of(o)
	}
	return out, nil
}

// signed is whether jws is a JSON web signature of st as it was before the signature was attached (xAPI 2.6). The
// signature itself can only be checked by the certificate it may carry.
func signed(st map[string]any, jws []byte) bool {
	p := strings.Split(string(jws), ".")
	if len(p) != 3 {
		return false
	}
	var raw [3][]byte
	for i := range p {
		var err error
		if raw[i], err = base64.RawURLEncoding.DecodeString(p[i]); err != nil {
			return false
		}
	}
	var head, was map[string]any
	if StrictJSON(raw[0], &head) != nil || StrictJSON(raw[1], &was) != nil {
		return false
	}
	name, _ := head["alg"].(string)
	alg, ok := map[string]x509.SignatureAlgorithm{"RS256": x509.SHA256WithRSA, "RS384": x509.SHA384WithRSA, "RS512": x509.SHA512WithRSA}[name]
	if !ok {
		return false
	}
	if x5c, has := head["x5c"]; has {
		chain, _ := x5c.([]any)
		if len(chain) == 0 {
			return false
		}
		first, _ := chain[0].(string)
		der, err := base64.StdEncoding.DecodeString(first)
		if err != nil {
			return false
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil || cert.CheckSignature(alg, []byte(p[0]+"."+p[1]), raw[2]) != nil {
			return false
		}
	}
	for k, v := range was {
		if k != "attachments" && !reflect.DeepEqual(v, st[k]) {
			return false
		}
	}
	return was["actor"] != nil && was["verb"] != nil && was["object"] != nil
}

// find answers a GET of statements, one or a page of them.
func (a Access) find(ctx context.Context, req Request, q url.Values, err error) (Answer, error) {
	if a.Read == nil {
		return Answer{}, refuse("a credential that does not read")
	}
	// Said of every answer, a refusal too, and taken before the statements are found.
	through := a.Read.Through()
	said := func(a Answer) Answer {
		if a.Header == nil {
			a.Header = http.Header{}
		}
		a.Header.Set("X-Experience-API-Consistent-Through", stamp(through.UTC()))
		return a
	}
	if err != nil {
		return said(Answer{}), err
	}
	want, format, files, err := asked(q)
	if err != nil {
		return said(Answer{}), err
	}
	if files {
		want.Limit = min(want.Limit, filesPage)
	}
	want.Limit++ // whether there is more
	bodies, err := a.Read.Find(ctx, want)
	want.Limit--
	switch {
	case errors.Is(err, ErrCursor):
		return said(Answer{}), bad("a more link that leads nowhere")
	case err != nil:
		return Answer{}, err
	case want.ID != "" && len(bodies) == 0:
		return said(Answer{}), &Refusal{http.StatusNotFound, "no such statement"}
	}
	more := ""
	list, ids := []any{}, []string{}
	for i, b := range bodies {
		var st map[string]any
		if err := StrictJSON(b, &st); err != nil {
			return Answer{}, err
		}
		if i == want.Limit {
			q.Set("cursor", ids[i-1])
			more = a.Base + "statements?" + q.Encode()
			break
		}
		if format != "exact" {
			inFormat(st, format, req.Header.Get("Accept-Language"))
		}
		id, _ := st["id"].(string)
		list, ids = append(list, st), append(ids, strings.ToLower(id))
	}
	var v any = map[string]any{"statements": list, "more": more}
	if want.ID != "" {
		v = list[0]
	}
	b, err := json.Marshal(v)
	if err != nil {
		return Answer{}, err
	}
	out := answer(http.StatusOK, b)
	if files {
		fs, err := a.Read.Files(ctx, ids)
		if err != nil {
			return Answer{}, err
		}
		var ct string
		if out.Body, ct, err = Multipart(b, fs); err != nil {
			return Answer{}, err
		}
		out.Header.Set("Content-Type", ct)
	}
	return said(out), nil
}

// Multipart is statements with their files as one multipart/mixed body, and its content type.
func Multipart(statements []byte, files []File) ([]byte, string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	add := func(h textproto.MIMEHeader, content []byte) error {
		p, err := w.CreatePart(h)
		if err == nil {
			_, err = p.Write(content)
		}
		return err
	}
	err := add(textproto.MIMEHeader{"Content-Type": {"application/json"}}, statements)
	for _, f := range files {
		h := textproto.MIMEHeader{"Content-Transfer-Encoding": {"binary"}, "X-Experience-API-Hash": {f.SHA2}}
		if f.Type != "" {
			h.Set("Content-Type", f.Type)
		}
		err = errors.Join(err, add(h, f.Content))
	}
	err = errors.Join(err, w.Close()) // the closing boundary, before the body is read
	return b.Bytes(), "multipart/mixed; boundary=" + w.Boundary(), err
}

// asked reads a statements query (xAPI communication 2.1.3).
func asked(q url.Values) (want Query, format string, files bool, err error) {
	want.Limit, format = PageSize, "exact"
	one := q.Has("statementId") || q.Has("voidedStatementId")
	if one && (!among(q, "statementId", "voidedStatementId", "attachments", "format") || q.Has("statementId") && q.Has("voidedStatementId")) {
		return want, "", false, bad("one statement asked with more than its format")
	}
	for k, v := range q {
		s := v[0]
		ok := true
		truth := func(b *bool) { *b, ok = s == "true", s == "true" || s == "false" }
		switch k {
		case "statementId", "voidedStatementId", "cursor", "registration":
			ok = uuidRE.MatchString(s)
			s = strings.ToLower(s)
			switch k {
			case "cursor":
				want.After = s
			case "registration":
				want.Registration = s
			default:
				want.ID, want.Voided = s, k == "voidedStatementId"
			}
		case "agent":
			a, err := agentOf(s)
			if err != nil {
				return want, "", false, err
			}
			want.Agent = digest(identifier(a))
		case "verb":
			want.Verb, ok = s, iriRE.MatchString(s)
		case "activity":
			want.Activity, ok = digest(activityTerm(s)), iriRE.MatchString(s)
		case "since":
			want.Since, ok = parseTime(s)
		case "until":
			want.Until, ok = parseTime(s)
		case "limit":
			n, err := strconv.Atoi(s)
			if ok = err == nil && n >= 0; ok && n > 0 {
				want.Limit = min(n, PageSize)
			}
		case "format":
			format, ok = s, slices.Contains([]string{"ids", "exact", "canonical"}, s)
		case "related_agents":
			truth(&want.RelatedAgents)
		case "related_activities":
			truth(&want.RelatedActivities)
		case "ascending":
			truth(&want.Ascending)
		case "attachments":
			truth(&files)
		default:
			ok = false
		}
		if !ok {
			return want, "", false, bad("a statements query with a value or key xAPI does not take")
		}
	}
	return want, format, files, nil
}

// documents answers a request of one document of a resource, or of all under its key.
func (a Access) documents(ctx context.Context, req Request, q url.Values) (Answer, error) {
	k, id, need := Key{Resource: req.Resource}, "profileId", []string{"activityId"}
	switch req.Resource {
	case "activities/state":
		id, need = "stateId", []string{"activityId", "agent"}
	case "agents/profile":
		need = []string{"agent"}
	}
	keys := append([]string{id}, need...)
	one := q.Has(id)
	if req.Resource == "activities/state" {
		keys = append(keys, "registration")
	}
	if req.Method == "GET" && !one {
		keys = append(keys, "since")
	}
	switch {
	case !slices.Contains([]string{"GET", "PUT", "POST", "DELETE"}, req.Method):
		return Answer{}, notAllowed
	case !among(q, keys...) || slices.ContainsFunc(need, func(k string) bool { return !q.Has(k) }):
		return Answer{}, bad("a document request with a key missing or too many")
	case one && q.Get(id) == "", !one && req.Method != "GET" && !(req.Method == "DELETE" && id == "stateId"):
		return Answer{}, bad("a document request without its ID")
	}
	k.ID, k.Activity, k.Registration = q.Get(id), q.Get("activityId"), strings.ToLower(q.Get("registration"))
	if q.Has("activityId") && !iriRE.MatchString(k.Activity) || q.Has("registration") && !uuidRE.MatchString(k.Registration) {
		return Answer{}, bad("a document request with a malformed activity or registration")
	}
	if q.Has("agent") {
		m, err := agentOf(q.Get("agent"))
		if err != nil {
			return Answer{}, err
		}
		k.Agent = identifier(m)
	}
	if len(k.Activity)+len(k.Agent)+len(k.ID) > 2000 {
		return Answer{}, bad("a document under too long a name")
	}
	if !one {
		since, ok := parseTime(q.Get("since"))
		if q.Has("since") && !ok {
			return Answer{}, bad("a since that is no time")
		}
		ids, err := a.Docs.Documents(ctx, k, since)
		if err != nil {
			return Answer{}, err
		}
		if req.Method == "DELETE" {
			for _, k.ID = range ids {
				if err := a.Docs.PutDocument(ctx, k, nil); err != nil {
					return Answer{}, err
				}
			}
			return answer(http.StatusNoContent, nil), nil
		}
		b, err := json.Marshal(append([]string{}, ids...))
		return answer(http.StatusOK, b), err
	}
	d, err := a.Docs.Document(ctx, k)
	if err != nil {
		return Answer{}, err
	}
	if req.Method == "GET" {
		if d == nil {
			return answer(http.StatusNotFound, nil), nil
		}
		return document(d), nil
	}
	match, none := req.Header.Get("If-Match"), req.Header.Get("If-None-Match")
	switch {
	case match != "" && (d == nil || match != "*" && !slices.Contains(tags(match), etag(d))),
		none != "" && d != nil && (none == "*" || slices.Contains(tags(none), etag(d))):
		return answer(http.StatusPreconditionFailed, nil), nil
	case req.Method == "PUT" && match == "" && none == "" && req.Resource != "activities/state":
		// xAPI communication 3.1 asks it of the profiles, which more than one may write.
		if d == nil {
			return Answer{}, bad("a profile put without If-Match or If-None-Match")
		}
		return Answer{}, &Refusal{http.StatusConflict, "a profile there already, put without If-Match or If-None-Match"}
	case req.Method == "DELETE":
		return answer(http.StatusNoContent, nil), a.Docs.PutDocument(ctx, k, nil)
	}
	n := &Document{Type: req.Header.Get("Content-Type"), Content: req.Body, Updated: now()}
	if n.Type == "" {
		n.Type = "application/octet-stream"
	}
	if req.Method == "POST" { // xAPI 2.2: one JSON object into another, key by key
		var was, add map[string]json.RawMessage
		if !isJSON(n.Type) || json.Unmarshal(n.Content, &add) != nil || add == nil ||
			d != nil && (!isJSON(d.Type) || json.Unmarshal(d.Content, &was) != nil || was == nil) {
			return Answer{}, bad("a document that is no JSON object, posted or posted to")
		}
		if d != nil {
			maps.Copy(was, add)
			if n.Content, err = json.Marshal(was); err != nil {
				return Answer{}, err
			}
		}
	}
	return answer(http.StatusNoContent, nil), a.Docs.PutDocument(ctx, k, n)
}

// HTTP answers r, a request of resource under an xAPI endpoint, with what serve makes of it, its body at most limit
// bytes. serve gets the request without the alternate syntax. It returns the *Refusal it answered, for the log, or
// another error, which it leaves the caller to answer.
func HTTP(w http.ResponseWriter, r *http.Request, resource string, limit int64, serve func(Request) (Answer, error)) error {
	w.Header().Set("X-Experience-API-Version", "1.0.3")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var a Answer
	if err != nil {
		err = &Refusal{http.StatusRequestEntityTooLarge, "a body too long"}
	} else {
		var req Request
		if req, err = Plain(Request{r.Method, resource, r.URL.RawQuery, r.Header, body}); err == nil {
			a, err = serve(req)
		}
	}
	maps.Copy(w.Header(), a.Header)
	if err != nil {
		var no *Refusal
		if !errors.As(err, &no) {
			return err
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(no.Status)
		fmt.Fprintf(w, "%s: %s.\n", http.StatusText(no.Status), no.Rule)
		return err
	}
	w.WriteHeader(a.Status)
	w.Write(a.Body)
	return nil
}

func etag(d *Document) string {
	s := sha1.Sum(d.Content) // xAPI communication 3.1 names it; it guards nothing
	return "\"" + hex.EncodeToString(s[:]) + "\""
}
