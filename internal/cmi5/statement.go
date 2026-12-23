package cmi5

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"mime"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/language"
)

const verbVoided = adl + "voided"

// Term is what a statement is found under by an agent or activity filter, as a digest of one length: Broad when only
// related_agents or related_activities finds it there.
type Term struct {
	Value string
	Broad bool
}

var (
	iriRE       = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9+.-]*:[^\\x00-\\x20<>\"]+$")
	mailRE      = regexp.MustCompile(`^mailto:[^@\x00-\x20]+@[^@\x00-\x20]+$`)
	sha1RE      = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	sha2RE      = regexp.MustCompile(`^([0-9a-fA-F]{56}|[0-9a-fA-F]{64}|[0-9a-fA-F]{96}|[0-9a-fA-F]{128})$`)
	versionRE   = regexp.MustCompile(`^1\.0(\.\d+)?$`)
	timestampRE = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)([.,]\d+)?(Z|[+-]\d\d(:?\d\d)?)$`)

	identifiers = []string{"mbox", "mbox_sha1sum", "openid", "account"}
	// components are the interaction component lists, by the interactionTypes that take them (xAPI 2.4.4.1).
	components = map[string][]string{"choices": {"choice", "sequencing"}, "scale": {"likert"}, "source": {"matching"},
		"target": {"matching"}, "steps": {"performance"}}
	interactions = []string{"true-false", "choice", "fill-in", "long-fill-in", "matching", "performance", "sequencing", "likert", "numeric", "other"}
)

// checker judges a decoded statement by the xAPI 1.0.3 data rules (part 2, section 2) and keeps the first it breaks.
type checker struct{ rule string }

// Validate refuses with 400 a statement that is not one by xAPI 1.0.3, whoever sends it.
func Validate(st map[string]any) error {
	c := &checker{}
	c.statement(st, false)
	if c.rule != "" {
		return bad(c.rule)
	}
	return nil
}

func (c *checker) bad(rule string) {
	if c.rule == "" {
		c.rule = rule
	}
}

func (c *checker) must(ok bool, rule string) {
	if !ok {
		c.bad(rule)
	}
}

// fields is v as an object that has every key of must and no key but those and may's.
func (c *checker) fields(v any, what, must, may string) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		c.bad(what + " that is no object")
		return nil
	}
	need := strings.Fields(must)
	for _, k := range need {
		if _, has := m[k]; !has {
			c.bad(what + " without its " + k)
		}
	}
	known := append(need, strings.Fields(may)...)
	for k := range m {
		c.must(slices.Contains(known, k), what+" with a property xAPI does not define")
	}
	return m
}

// opt judges m[k] by f when it is there; null is there, and is no value.
func opt(m map[string]any, k string, f func(any)) {
	if v, has := m[k]; has {
		f(v)
	}
}

func (c *checker) matches(re *regexp.Regexp, what string) func(any) {
	return func(v any) {
		s, ok := v.(string)
		c.must(ok && re.MatchString(s), what)
	}
}

func (c *checker) iri(what string) func(any) { return c.matches(iriRE, what+" that is no IRI") }

func (c *checker) text(what string) func(any) {
	return func(v any) {
		_, ok := v.(string)
		c.must(ok, what+" that is no string")
	}
}

func (c *checker) truth(what string) func(any) {
	return func(v any) {
		_, ok := v.(bool)
		c.must(ok, what+" that is no boolean")
	}
}

func (c *checker) list(what string, f func(any)) func(any) {
	return func(v any) {
		l, ok := v.([]any)
		c.must(ok, what+" that is no list")
		for _, x := range l {
			f(x)
		}
	}
}

func isLanguage(s string) bool {
	_, err := language.Parse(s)
	_, unknown := err.(language.ValueError) // well formed, only not registered
	return s != "" && !strings.Contains(s, "_") && (err == nil || unknown)
}

func (c *checker) languages(v any) {
	m, ok := v.(map[string]any)
	c.must(ok, "a language map that is no object")
	for k, x := range m {
		c.must(isLanguage(k), "a language map with a key that is no language")
		c.text("a language map entry")(x)
	}
}

func (c *checker) extensions(v any) {
	m, ok := v.(map[string]any)
	c.must(ok, "extensions that are no object")
	for k := range m {
		c.iri("an extension key")(k)
	}
}

func parseTime(s string) (time.Time, bool) {
	m := timestampRE.FindStringSubmatch(s)
	if m == nil || strings.HasPrefix(m[3], "-00") && strings.Trim(m[3], "-0:") == "" {
		return time.Time{}, false
	}
	zone := m[3]
	if len(zone) == 3 {
		zone += ":00"
	} else if len(zone) == 5 {
		zone = zone[:3] + ":" + zone[3:]
	}
	t, err := time.Parse(time.RFC3339Nano, m[1]+strings.Replace(m[2], ",", ".", 1)+zone)
	return t, err == nil
}

func (c *checker) time(v any) {
	s, _ := v.(string)
	_, ok := parseTime(s)
	c.must(ok, "a time that is no ISO 8601 timestamp")
}

func (c *checker) statement(v any, sub bool) {
	what, may := "a statement", "id result context timestamp stored authority version attachments"
	if sub {
		what, may = "a sub-statement", "objectType result context timestamp attachments"
	}
	st := c.fields(v, what, "actor verb object", may)
	opt(st, "id", c.matches(uuidRE, "a statement id that is no UUID"))
	c.actor(st["actor"])
	verb := c.fields(st["verb"], "a verb", "id", "display")
	c.iri("a verb id")(verb["id"])
	opt(verb, "display", c.languages)
	kind := c.object(st["object"], sub)
	c.must(verb["id"] != verbVoided || kind == "StatementRef", "a voiding statement whose object is no statement")
	opt(st, "result", c.result)
	opt(st, "context", func(v any) { c.context(v, kind) })
	opt(st, "timestamp", c.time)
	opt(st, "stored", c.time)
	opt(st, "version", c.matches(versionRE, "a version that is not 1.0"))
	opt(st, "attachments", c.list("attachments", c.attachment))
	opt(st, "authority", func(v any) {
		c.actor(v)
		if m, _ := v.(map[string]any); m["objectType"] == "Group" {
			l, _ := m["member"].([]any)
			c.must(identifier(m) == "" && len(l) == 2, "an authority group that is not of two agents")
		}
	})
}

// object judges a statement's object and returns its type.
func (c *checker) object(v any, sub bool) string {
	m, _ := v.(map[string]any)
	kind, has := m["objectType"].(string)
	if _, set := m["objectType"]; !set {
		kind, has = "Activity", true
	}
	switch {
	case !has:
		c.bad("an object with a type that is no string")
	case kind == "Activity":
		c.activity(v)
	case kind == "Agent", kind == "Group":
		c.actor(v)
	case kind == "StatementRef":
		c.reference(v)
	case kind == "SubStatement" && !sub:
		c.statement(v, true)
	default:
		c.bad("an object of a type xAPI does not take there")
	}
	return kind
}

func (c *checker) reference(v any) {
	m := c.fields(v, "a statement reference", "objectType id", "")
	c.must(m["objectType"] == "StatementRef", "a statement reference of another type")
	c.matches(uuidRE, "a statement reference that is no UUID")(m["id"])
}

func (c *checker) actor(v any) {
	m, _ := v.(map[string]any)
	group := m["objectType"] == "Group"
	may := "objectType name mbox mbox_sha1sum openid account"
	if group {
		may += " member"
	}
	m = c.fields(v, "an actor", "", may)
	if t, has := m["objectType"]; has && !group {
		c.must(t == "Agent", "an actor that is neither Agent nor Group")
	}
	opt(m, "name", c.text("a name"))
	n := 0
	for _, k := range identifiers {
		if _, has := m[k]; has {
			n++
		}
	}
	_, members := m["member"]
	c.must(n == 1 || n == 0 && group && members, "an actor without exactly one identifier")
	opt(m, "mbox", c.matches(mailRE, "an mbox that is no mailto IRI"))
	opt(m, "mbox_sha1sum", c.matches(sha1RE, "an mbox_sha1sum that is no SHA-1"))
	opt(m, "openid", c.iri("an openid"))
	opt(m, "account", func(v any) {
		a := c.fields(v, "an account", "homePage name", "")
		c.iri("an account's home page")(a["homePage"])
		c.text("an account name")(a["name"])
	})
	opt(m, "member", c.list("members", func(v any) {
		a, _ := v.(map[string]any)
		c.must(a["objectType"] != "Group", "a group in a group")
		c.actor(v)
	}))
}

func (c *checker) activity(v any) {
	m := c.fields(v, "an activity", "id", "objectType definition")
	if t, has := m["objectType"]; has {
		c.must(t == "Activity", "an activity of another type")
	}
	c.iri("an activity id")(m["id"])
	opt(m, "definition", func(v any) {
		d := c.fields(v, "a definition", "", "name description type moreInfo extensions interactionType correctResponsesPattern choices scale source target steps")
		opt(d, "name", c.languages)
		opt(d, "description", c.languages)
		opt(d, "type", c.iri("an activity type"))
		opt(d, "moreInfo", c.iri("a moreInfo"))
		opt(d, "extensions", c.extensions)
		kind, _ := d["interactionType"].(string)
		opt(d, "interactionType", func(any) { c.must(slices.Contains(interactions, kind), "an interaction type xAPI does not define") })
		opt(d, "correctResponsesPattern", func(v any) {
			c.must(kind != "", "a response pattern without an interaction type")
			c.list("a response pattern", c.text("a response"))(v)
		})
		for k, kinds := range components {
			opt(d, k, func(v any) {
				c.must(slices.Contains(kinds, kind), "interaction components of another interaction type")
				seen := map[any]bool{}
				c.list("interaction components", func(v any) {
					m := c.fields(v, "an interaction component", "id", "description")
					id, ok := m["id"].(string)
					c.must(ok && !seen[id], "an interaction component id that is no string, or is there twice")
					seen[id] = true
					opt(m, "description", c.languages)
				})(v)
			})
		}
	})
}

func number(v any) (float64, bool) {
	n, ok := v.(json.Number)
	f, err := n.Float64()
	return f, ok && err == nil
}

func (c *checker) result(v any) {
	m := c.fields(v, "a result", "", "score success completion response duration extensions")
	opt(m, "success", c.truth("a success"))
	opt(m, "completion", c.truth("a completion"))
	opt(m, "response", c.text("a response"))
	opt(m, "duration", func(v any) {
		d, _ := v.(string)
		c.must(isDuration(d), "a duration that is not ISO 8601")
	})
	opt(m, "extensions", c.extensions)
	opt(m, "score", func(v any) {
		s := c.fields(v, "a score", "", "scaled raw min max")
		n := map[string]float64{"scaled": 0, "raw": math.NaN(), "min": math.NaN(), "max": math.NaN()} // no comparison holds with NaN
		for k := range s {
			f, ok := number(s[k])
			c.must(ok, "a score that is no number")
			n[k] = f
		}
		c.must(math.Abs(n["scaled"]) <= 1 && !(n["min"] >= n["max"]) && !(n["raw"] < n["min"]) && !(n["raw"] > n["max"]), "a score out of its range")
	})
}

func (c *checker) context(v any, object string) {
	m := c.fields(v, "a context", "", "registration instructor team contextActivities revision platform language statement extensions")
	opt(m, "registration", c.matches(uuidRE, "a registration that is no UUID"))
	opt(m, "instructor", c.actor)
	opt(m, "team", func(v any) {
		g, _ := v.(map[string]any)
		c.must(g["objectType"] == "Group", "a team that is no group")
		c.actor(v)
	})
	for _, k := range []string{"revision", "platform"} {
		opt(m, k, func(v any) {
			c.must(object == "Activity", "a revision or platform where the object is no activity")
			c.text("a revision or platform")(v)
		})
	}
	opt(m, "language", func(v any) {
		s, _ := v.(string)
		c.must(isLanguage(s), "a language that is none")
	})
	opt(m, "statement", c.reference)
	opt(m, "extensions", c.extensions)
	opt(m, "contextActivities", func(v any) {
		for _, x := range c.fields(v, "context activities", "", "parent grouping category other") {
			if _, one := x.(map[string]any); one {
				c.activity(x)
			} else {
				c.list("context activities", c.activity)(x)
			}
		}
	})
}

func (c *checker) attachment(v any) {
	m := c.fields(v, "an attachment", "usageType display contentType length sha2", "description fileUrl")
	c.iri("a usage type")(m["usageType"])
	c.languages(m["display"])
	opt(m, "description", c.languages)
	ct, _ := m["contentType"].(string)
	_, _, err := mime.ParseMediaType(ct)
	c.must(err == nil && strings.Contains(ct, "/"), "an attachment's content type that is no media type")
	n, ok := m["length"].(json.Number)
	i, err := n.Int64()
	c.must(ok && err == nil && i >= 0, "an attachment's length that is no whole number")
	c.matches(sha2RE, "an attachment's sha2 that is no SHA-2")(m["sha2"])
	opt(m, "fileUrl", c.iri("a file URL"))
}

// lists makes a list of each context activity given alone, as a record store answers them (xAPI 2.4.6.2).
func lists(st map[string]any) {
	ctx, _ := st["context"].(map[string]any)
	ca, _ := ctx["contextActivities"].(map[string]any)
	for k, v := range ca {
		if _, one := v.(map[string]any); one {
			ca[k] = []any{v}
		}
	}
	if o, _ := st["object"].(map[string]any); o["objectType"] == "SubStatement" {
		lists(o)
	}
}

// identifier is the key an agent or identified group is known by; empty for an anonymous group.
func identifier(a map[string]any) string {
	for _, k := range identifiers[:3] {
		if s, ok := a[k].(string); ok {
			return fmt.Sprintf("%s %q", k, s)
		}
	}
	if acc, ok := a["account"].(map[string]any); ok {
		return fmt.Sprintf("account %q %q", acc["homePage"], acc["name"])
	}
	return ""
}

// terms is what the agent and activity filters find st under (xAPI communication 2.1.3).
func terms(st map[string]any) []Term {
	found := map[string]bool{} // whether only broadly
	add := func(value string, broad bool) {
		if was, has := found[value]; value != "" && (!has || was) {
			found[value] = broad
		}
	}
	agent := func(v any, broad bool) {
		a, _ := v.(map[string]any)
		add(identifier(a), broad)
		l, _ := a["member"].([]any)
		for _, x := range l {
			m, _ := x.(map[string]any)
			add(identifier(m), broad)
		}
	}
	activity := func(v any, broad bool) {
		a, _ := v.(map[string]any)
		if id, _ := a["id"].(string); id != "" {
			add(activityTerm(id), broad)
		}
	}
	var walk func(st map[string]any, broad bool)
	walk = func(st map[string]any, broad bool) {
		agent(st["actor"], broad)
		o, _ := st["object"].(map[string]any)
		switch o["objectType"] {
		case "Agent", "Group":
			agent(o, broad)
		case "SubStatement":
			walk(o, true)
		case "StatementRef":
		default:
			activity(o, broad)
		}
		agent(st["authority"], true)
		ctx, _ := st["context"].(map[string]any)
		agent(ctx["instructor"], true)
		agent(ctx["team"], true)
		ca, _ := ctx["contextActivities"].(map[string]any)
		for _, v := range ca {
			l, _ := v.([]any)
			for _, x := range l {
				activity(x, true)
			}
		}
	}
	walk(st, false)
	out := make([]Term, 0, len(found))
	for v, broad := range found {
		out = append(out, Term{digest(v), broad})
	}
	return out
}

func activityTerm(id string) string { return "activity " + id }

func digest(term string) string {
	s := sha256.Sum256([]byte(term))
	return hex.EncodeToString(s[:])
}

// inFormat is st as format asks: ids names each thing by its identifier alone, canonical gives each language map in the
// one language that suits accept best.
func inFormat(st map[string]any, format, accept string) {
	short := func(v any) any { return v }
	langs := func(m map[string]any, keys ...string) {}
	if format == "ids" {
		short = shortened
	} else {
		want, _, _ := language.ParseAcceptLanguage(accept)
		langs = func(m map[string]any, keys ...string) {
			for _, k := range keys {
				if lm, _ := m[k].(map[string]any); len(lm) > 1 {
					m[k] = oneLanguage(lm, want)
				}
			}
		}
	}
	activity := func(v any) any {
		a, _ := v.(map[string]any)
		d, _ := a["definition"].(map[string]any)
		langs(d, "name", "description")
		for k := range components {
			l, _ := d[k].([]any)
			for _, x := range l {
				m, _ := x.(map[string]any)
				langs(m, "description")
			}
		}
		return short(v)
	}
	for _, k := range []string{"actor", "authority"} {
		if v, has := st[k]; has {
			st[k] = short(v)
		}
	}
	verb, _ := st["verb"].(map[string]any)
	langs(verb, "display")
	st["verb"] = short(verb)
	switch o, _ := st["object"].(map[string]any); o["objectType"] {
	case "SubStatement":
		inFormat(o, format, accept)
	case "StatementRef":
	default:
		st["object"] = activity(o)
	}
	ctx, _ := st["context"].(map[string]any)
	for _, k := range []string{"instructor", "team"} {
		if v, has := ctx[k]; has {
			ctx[k] = short(v)
		}
	}
	ca, _ := ctx["contextActivities"].(map[string]any)
	for _, v := range ca {
		l, _ := v.([]any)
		for i := range l {
			l[i] = activity(l[i])
		}
	}
	files, _ := st["attachments"].([]any)
	for _, v := range files {
		m, _ := v.(map[string]any)
		langs(m, "display", "description")
	}
}

// shortened is an agent, group, verb or activity with only what identifies it.
func shortened(v any) any {
	m, _ := v.(map[string]any)
	out := map[string]any{}
	for _, k := range append([]string{"id"}, identifiers...) {
		if x, has := m[k]; has {
			out[k] = x
		}
	}
	if m["objectType"] == "Group" {
		out["objectType"] = "Group"
		if l, _ := m["member"].([]any); identifier(m) == "" {
			ms := make([]any, len(l))
			for i := range l {
				ms[i] = shortened(l[i])
			}
			out["member"] = ms
		}
	} else if m["objectType"] == "Agent" {
		out["objectType"] = "Agent"
	}
	return out
}

func oneLanguage(m map[string]any, want []language.Tag) map[string]any {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	have := make([]language.Tag, len(keys))
	for i, k := range keys {
		have[i] = language.Make(k)
	}
	_, i, _ := language.NewMatcher(have).Match(want...)
	return map[string]any{keys[i]: m[keys[i]]}
}
