package catalog

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/cmi5"
)

// xmlNS is the namespace the xml prefix always names; xsiNS the one of schema instance attributes.
const (
	xmlNS = "http://www.w3.org/XML/1998/namespace"
	xsiNS = "http://www.w3.org/2001/XMLSchema-instance"
	// xmlnsNS is the namespace of namespace declarations themselves, which no prefix may be bound to.
	xmlnsNS = "http://www.w3.org/2000/xmlns/"
)

// xnode is one element of a parsed cmi5.xml: the model Guildhall checks and writes the effective cmi5.xml from.
type xnode struct {
	name  xml.Name   // the namespace URI and local name
	attrs []xml.Attr // resolved, without namespace declarations
	kids  []*xnode
	text  strings.Builder
	mixed bool // it holds text other than literal white space, such as a character reference
}

// xmlSpace is the white space XML ignores between elements.
const xmlSpace = " \t\r\n"

// xmlDecl is an XML 1.0 declaration as the grammar orders it: version, then an encoding and standalone if given.
var xmlDecl = regexp.MustCompile(`^<\?xml[ \t\r\n]+version[ \t\r\n]*=[ \t\r\n]*("1\.0"|'1\.0')([ \t\r\n]+encoding[ \t\r\n]*=[ \t\r\n]*("[A-Za-z][A-Za-z0-9._-]*"|'[A-Za-z][A-Za-z0-9._-]*'))?([ \t\r\n]+standalone[ \t\r\n]*=[ \t\r\n]*("(yes|no)"|'(yes|no)'))?[ \t\r\n]*\?>$`)

var xmlEncoding = regexp.MustCompile(`encoding\s*=\s*["']([^"']*)["']`)

// parseCmi5 parses cmi5.xml strictly, refusing what could make two readers see two documents: a DOCTYPE (so no DTD or
// external entity), a processing instruction, an encoding other than UTF-8, an undefined entity or prefix, an
// attribute given twice (also through two prefixes of one namespace), text outside the root, a second root, or
// elements nested deeper than maxXMLDepth. Nothing is fetched.
func parseCmi5(raw []byte) (*xnode, error) {
	bad := func(format string, args ...any) (*xnode, error) {
		return nil, fmt.Errorf("cmi5.xml: "+format, args...)
	}
	base := 0
	if bytes.HasPrefix(raw, []byte("\xef\xbb\xbf")) {
		base = 3
	}
	if end := bytes.Index(raw[base:], []byte("?>")); bytes.HasPrefix(raw[base:], []byte("<?xml")) && end > 0 {
		decl := raw[base : base+end+2]
		if m := xmlEncoding.FindSubmatch(decl); m != nil && !strings.EqualFold(string(m[1]), "utf-8") {
			return bad("it is encoded as %s; save it as UTF-8", m[1])
		}
		if !xmlDecl.Match(decl) {
			return bad("its declaration %q is not <?xml version=\"1.0\" encoding=\"UTF-8\"?> (version first, then encoding and standalone if given)", decl)
		}
	}
	// Every character must be one XML allows, comments included, before encoding/xml reads (and drops) any of it.
	for i, r := range string(raw[base:]) {
		if !isXMLChar(r) || r == utf8.RuneError && !bytes.HasPrefix(raw[base+i:], []byte("\uFFFD")) {
			return bad("byte %d is not a character XML allows (%q); save the file as UTF-8 without control characters", base+i, raw[base+i:min(base+i+4, len(raw))])
		}
	}
	dec := xml.NewDecoder(bytes.NewReader(raw[base:]))
	dec.Strict = true
	type open struct {
		node *xnode
		raw  xml.Name
		ns   map[string]string
	}
	var stack []open
	var root *xnode
	first := true
	for {
		off := int(dec.InputOffset()) + base
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return bad("%v", err)
		}
		after := int(dec.InputOffset()) + base
		switch t := tok.(type) {
		case xml.ProcInst:
			if t.Target != "xml" || !first {
				return bad("the processing instruction <?%s?> is not taken; remove it", t.Target)
			}
		case xml.Directive:
			return bad("it has a DOCTYPE or other declaration (<!%.20s...>); a cmi5.xml takes no DTD or entities, so remove it", t)
		case xml.Comment:
			if c := raw[off+4 : after-3]; bytes.Contains(c, []byte("--")) || bytes.HasSuffix(c, []byte("-")) {
				return bad("a comment holds --, which XML does not allow; remove it")
			}
		case xml.CharData:
			// Checked as written: encoding/xml has already turned a character reference such as &#32; into the
			// character, and only literal white space may stand outside the root or between elements.
			literal := strings.Trim(string(raw[off:after]), xmlSpace) == ""
			if len(stack) == 0 {
				if !literal {
					return bad("it has text or a character reference outside its root element")
				}
				break
			}
			n := stack[len(stack)-1].node
			n.text.Write(t)
			n.mixed = n.mixed || !literal
		case xml.StartElement:
			switch {
			case len(stack) == 0 && root != nil:
				return bad("it has a second root element <%s>", t.Name.Local)
			case len(stack)+1 > maxXMLDepth:
				return bad("its elements nest more than %d deep", maxXMLDepth)
			}
			ns := map[string]string{"xml": xmlNS}
			if len(stack) > 0 {
				for k, v := range stack[len(stack)-1].ns {
					ns[k] = v
				}
			}
			seenRaw := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if seenRaw[a.Name] {
					return bad("<%s> gives the attribute %s twice", t.Name.Local, a.Name.Local)
				}
				seenRaw[a.Name] = true
				switch {
				case a.Name.Space == "xmlns" && (a.Value == "" || a.Name.Local == "xml" || a.Name.Local == "xmlns"):
					return bad("<%s> declares the prefix %s as %q; Guildhall takes no declaration of the prefixes xml and xmlns, and no empty one", t.Name.Local, a.Name.Local, a.Value)
				case (a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns") && (a.Value == xmlNS || a.Value == xmlnsNS):
					// Only the built-in xml prefix may name the XML namespace, and nothing may name the xmlns one.
					return bad("<%s> binds %q to a prefix of its own; use the built-in xml prefix, as in xml:lang", t.Name.Local, a.Value)
				case a.Name.Space == "xmlns":
					ns[a.Name.Local] = a.Value
				case a.Name.Space == "" && a.Name.Local == "xmlns":
					ns[""] = a.Value
				}
			}
			if err := wellFormedTag(raw[off:after], t); err != nil {
				return bad("%v", err)
			}
			n := &xnode{}
			resolve := func(name xml.Name, element bool) (xml.Name, bool) {
				if name.Space == "" {
					if element {
						return xml.Name{Space: ns[""], Local: name.Local}, true
					}
					return name, true
				}
				uri, ok := ns[name.Space]
				return xml.Name{Space: uri, Local: name.Local}, ok
			}
			var ok bool
			if n.name, ok = resolve(t.Name, true); !ok {
				return bad("<%s:%s> uses a prefix it never declares", t.Name.Space, t.Name.Local)
			}
			// An extension is left out of the effective cmi5.xml whole, so a cmi5 element inside one would never be
			// checked against the schema; Guildhall refuses it.
			if n.name.Space == cmi5NS && slices.ContainsFunc(stack, func(o open) bool { return o.node.other() }) {
				return bad("<%s> is a cmi5 element inside an extension of another namespace; move it out or remove it", t.Name.Local)
			}
			seen := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				name, ok := resolve(a.Name, false)
				if !ok {
					return bad("<%s> has the attribute %s:%s, whose prefix it never declares", t.Name.Local, a.Name.Space, a.Name.Local)
				}
				if seen[name] {
					return bad("<%s> gives the attribute %s twice", t.Name.Local, a.Name.Local)
				}
				switch {
				case name == xml.Name{Space: xmlNS, Local: "lang"}:
					if !xsLanguage.MatchString(a.Value) {
						return bad("<%s> has xml:lang %q, which is not a language tag such as en-US", t.Name.Local, a.Value)
					}
				case name.Space == xmlNS || name.Space == xsiNS:
					// Schema processors give these meaning (xsi:nil, xsi:type, xml:space), so Guildhall takes none of them.
					return bad("<%s> has the attribute %s:%s; Guildhall takes no xml: or xsi: attributes in cmi5.xml but xml:lang, so remove it", t.Name.Local, a.Name.Space, a.Name.Local)
				case name.Space == cmi5NS:
					return bad("<%s> has the attribute %s:%s in the cmi5 namespace; cmi5 attributes are written without a prefix", t.Name.Local, a.Name.Space, a.Name.Local)
				}
				if strings.ContainsAny(a.Value, "\t\r\n") {
					// XML reads a literal one as a space and a reference as itself; encoding/xml gives both as
					// the character, so Guildhall cannot write either back faithfully.
					return bad("<%s> has a tab or line break in its attribute %s; write the value on one line", t.Name.Local, a.Name.Local)
				}
				seen[name] = true
				n.attrs = append(n.attrs, xml.Attr{Name: name, Value: a.Value})
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1].node
				p.kids = append(p.kids, n)
			} else {
				root = n
			}
			stack = append(stack, open{n, t.Name, ns})
		case xml.EndElement:
			if len(stack) == 0 || stack[len(stack)-1].raw != t.Name {
				return bad("</%s> does not close the element open there", t.Name.Local)
			}
			if n := stack[len(stack)-1].node; len(n.kids) > 0 && (n.mixed || strings.Trim(n.text.String(), xmlSpace) != "") {
				return bad("<%s> mixes text and elements, which Guildhall does not take; keep text in elements of its own", t.Name.Local)
			}
			stack = stack[:len(stack)-1]
		}
		first = false
	}
	switch {
	case len(stack) > 0:
		return bad("<%s> is never closed", stack[len(stack)-1].raw.Local)
	case root == nil:
		return bad("it has no root element")
	}
	return root, nil
}

func (n *xnode) cmi(local string) bool { return n.name.Space == cmi5NS && n.name.Local == local }

// other is an element of another namespace, which the schema takes at the end of most of its elements (lax).
func (n *xnode) other() bool { return n.name.Space != "" && n.name.Space != cmi5NS }

func (n *xnode) attr(local string) (string, bool) {
	for _, a := range n.attrs {
		if a.Name.Space == "" && a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

func (n *xnode) String() string {
	if id, ok := n.attr("id"); ok {
		return fmt.Sprintf("<%s id=%q>", n.name.Local, id)
	}
	return "<" + n.name.Local + ">"
}

// outlineAU is one AU of an imported cmi5.xml, in document order.
type outlineAU struct {
	node         *xnode
	id, url      string
	moveOn       string // as written, or the default NotApplicable
	masteryScore *float64
	blocks       []string // the ids of the blocks it is in, outermost first
	external     bool     // url is an address outside the package

	launchMethod, launchParameters, entitlementKey string
}

// outline is what Guildhall takes from an imported cmi5.xml.
type outline struct {
	root     *xnode
	courseID string
	title    string
	aus      []outlineAU
	ids      map[string]bool // every course, objective, block and AU id
	lastItem *xnode          // the root's last au or block, after which appended AUs go
	ours     map[string]bool
}

// The schema's attribute values.
var (
	cmi5LaunchMethods = []string{"AnyWindow", "OwnWindow"}
	xsLanguage        = regexp.MustCompile(`^[a-zA-Z]{1,8}(-[a-zA-Z0-9]{1,8})*$`)
	// A masteryScore as Guildhall takes it, checked as written before any rounding: a decimal from 0 to 1, no sign or exponent.
	masteryText = regexp.MustCompile(`^(0(\.\d+)?|1(\.0+)?)$`)
)

// step is one part of an element's content model: an element (or au and block) from min to max times, or "##other",
// the extension elements of another namespace that may close it.
type step struct {
	name     string
	min, max int
}

const many = 1 << 30

// checkOutline validates a parsed cmi5.xml against the pinned CourseStructure.xsd, and against what Guildhall
// takes beyond it: unique absolute ids outside Guildhall's own namespace, objective references that name an objective, a
// masteryScore above 0, and AU URLs that name a file of the package or are absolute, which cmi5 allows and Approval refuses.
// ours holds the ids of the AUs Guildhall appended, the only ones that may be under its own namespace.
func checkOutline(root *xnode, has func(string) bool, ours map[string]bool) (*outline, error) {
	o := &outline{root: root, ids: map[string]bool{}, ours: ours}
	if !root.cmi("courseStructure") {
		return nil, fmt.Errorf("cmi5.xml: its root is <%s> in %q, not <courseStructure> in %s", root.name.Local, root.name.Space, cmi5NS)
	}
	if err := o.element(root, nil, []step{{"course", 1, 1}, {"objectives", 0, 1}, {"au|block", 1, many}, {"##other", 0, many}}); err != nil {
		return nil, err
	}
	objectives := map[string]bool{}
	for _, k := range root.kids {
		switch {
		case k.cmi("course"):
			if err := o.element(k, []string{"id"}, []step{{"title", 1, 1}, {"description", 1, 1}, {"##other", 0, many}}); err != nil {
				return nil, err
			}
			if err := o.id(k); err != nil {
				return nil, err
			}
			o.courseID, _ = k.attr("id")
			for _, t := range k.kids {
				if t.cmi("title") {
					o.title = firstLang(t)
				}
			}
		case k.cmi("objectives"):
			if err := o.element(k, nil, []step{{"objective", 1, many}, {"##other", 0, many}}); err != nil {
				return nil, err
			}
			for _, obj := range k.kids {
				if !obj.cmi("objective") {
					continue
				}
				if err := o.objective(obj); err != nil {
					return nil, err
				}
				id, _ := obj.attr("id")
				objectives[id] = true
			}
		case k.cmi("au") || k.cmi("block"):
			o.lastItem = k
		}
	}
	for _, k := range root.kids {
		if k.cmi("au") || k.cmi("block") {
			if err := o.item(k, nil, objectives, has); err != nil {
				return nil, err
			}
		}
	}
	return o, nil
}

// element checks n's attributes (declared, plus another namespace's) and its content against steps; it holds
// no text but white space.
func (o *outline) element(n *xnode, declared []string, steps []step) error {
	for _, a := range n.attrs {
		if a.Name.Space == "" && slices.Contains(declared, a.Name.Local) || a.Name.Space != "" && a.Name.Space != cmi5NS {
			continue
		}
		return fmt.Errorf("cmi5.xml: %s has the attribute %s, which the cmi5 schema does not define there", n, a.Name.Local)
	}
	if strings.Trim(n.text.String(), xmlSpace) != "" {
		return fmt.Errorf("cmi5.xml: %s holds text where the cmi5 schema takes only elements", n)
	}
	i := 0
	for _, s := range steps {
		count := 0
		for i < len(n.kids) && count < s.max && matches(n.kids[i], s.name) {
			i, count = i+1, count+1
		}
		if count < s.min {
			return fmt.Errorf("cmi5.xml: %s needs <%s>%s", n, s.name, ifElse(i < len(n.kids), fmt.Sprintf(" before %s", kidName(n, i)), ""))
		}
	}
	if i < len(n.kids) {
		return fmt.Errorf("cmi5.xml: %s does not take %s there (the cmi5 schema's order is %s)", n, kidName(n, i), stepNames(steps))
	}
	for _, k := range n.kids {
		if err := text(k, matches(k, "title") || matches(k, "description")); err != nil {
			return err
		}
	}
	return nil
}

func kidName(n *xnode, i int) string {
	k := n.kids[i]
	if k.name.Space != cmi5NS {
		return fmt.Sprintf("<%s> in %q", k.name.Local, k.name.Space)
	}
	return "<" + k.name.Local + ">"
}

func stepNames(steps []step) string {
	var s []string
	for _, st := range steps {
		s = append(s, st.name)
	}
	return strings.Join(s, ", ")
}

func matches(n *xnode, name string) bool {
	switch name {
	case "##other":
		return n.other()
	case "au|block":
		return n.cmi("au") || n.cmi("block")
	}
	return n.cmi(name)
}

// text checks a title or description: langstrings, each text with an optional language, then extensions.
func text(n *xnode, is bool) error {
	if !is {
		return nil
	}
	o := &outline{}
	if err := o.element(n, nil, []step{{"langstring", 1, many}, {"##other", 0, many}}); err != nil {
		return err
	}
	for _, l := range n.kids {
		if !l.cmi("langstring") {
			continue
		}
		for _, a := range l.attrs {
			if !(a.Name.Space == "" && a.Name.Local == "lang" || a.Name.Space != "" && a.Name.Space != cmi5NS) {
				return fmt.Errorf("cmi5.xml: a langstring in %s has the attribute %s, which the cmi5 schema does not define", n, a.Name.Local)
			}
		}
		if lang, ok := l.attr("lang"); ok && !xsLanguage.MatchString(lang) {
			return fmt.Errorf("cmi5.xml: a langstring in %s has lang %q, which is not a language tag such as en-US", n, lang)
		}
		if len(l.kids) > 0 {
			return fmt.Errorf("cmi5.xml: a langstring in %s holds an element; it holds only text", n)
		}
	}
	return nil
}

// firstLang is a title's or description's first langstring.
func firstLang(n *xnode) string {
	for _, l := range n.kids {
		if l.cmi("langstring") {
			return strings.TrimSpace(l.text.String())
		}
	}
	return ""
}

// id checks and records n's id: an absolute IRI with no white space, used once in the package, and outside Guildhall's
// own https://guildhall.invalid/, so no publisher's id can pass for a unit Guildhall generated.
func (o *outline) id(n *xnode) error {
	id, ok := n.attr("id")
	u, err := url.Parse(id)
	switch {
	case !ok || id == "":
		return fmt.Errorf("cmi5.xml: %s needs an id", n)
	case strings.ContainsAny(id, xmlSpace) || err != nil || !u.IsAbs():
		return fmt.Errorf("cmi5.xml: %s: the id is not an absolute IRI without spaces, such as https://publisher.example/course/1", n)
	case cmi5.Ours(id) && !o.ours[id]:
		return fmt.Errorf("cmi5.xml: %s: the id is under https://guildhall.invalid/, which only Guildhall's own units use; a package cannot claim it", n)
	case o.ids[id]:
		return fmt.Errorf("cmi5.xml: %s: the id is used twice; every course, objective, block and AU id is unique", n)
	}
	o.ids[id] = true
	return nil
}

// objective checks one of the Course's objectives: an id, a title and a description, nothing else.
func (o *outline) objective(n *xnode) error {
	for _, a := range n.attrs {
		if a.Name != (xml.Name{Local: "id"}) {
			return fmt.Errorf("cmi5.xml: %s has the attribute %s, which an objective does not take", n, a.Name.Local)
		}
	}
	if strings.Trim(n.text.String(), xmlSpace) != "" {
		return fmt.Errorf("cmi5.xml: %s holds text where the cmi5 schema takes only elements", n)
	}
	var names []string
	for _, k := range n.kids {
		names = append(names, k.name.Local)
		if err := text(k, k.cmi("title") || k.cmi("description")); err != nil {
			return err
		}
		if !k.cmi("title") && !k.cmi("description") {
			names = append(names, "?")
		}
	}
	if slices.Sort(names); !slices.Equal(names, []string{"description", "title"}) {
		return fmt.Errorf("cmi5.xml: %s needs one title and one description, and nothing else", n)
	}
	return o.id(n)
}

// references checks a block's or AU's objectives: each names an objective of the Course.
func references(n *xnode, objectives map[string]bool) error {
	o := &outline{}
	if err := o.element(n, nil, []step{{"objective", 1, many}, {"##other", 0, many}}); err != nil {
		return err
	}
	for _, r := range n.kids {
		if !r.cmi("objective") {
			continue
		}
		ref, ok := r.attr("idref")
		if len(r.attrs) != 1 || !ok || len(r.kids) > 0 || r.text.Len() > 0 {
			return fmt.Errorf("cmi5.xml: an objective reference in %s is not an empty <objective idref=\"...\"/> (not even white space inside it)", n)
		}
		if !objectives[ref] {
			return fmt.Errorf("cmi5.xml: an objective reference names %q, which is not one of the course's objectives", ref)
		}
	}
	return nil
}

// item checks a block, with everything in it, or an AU, inside blocks.
func (o *outline) item(n *xnode, blocks []string, objectives map[string]bool, has func(string) bool) error {
	if n.cmi("block") {
		if err := o.element(n, []string{"id"}, []step{{"title", 1, 1}, {"description", 1, 1}, {"objectives", 0, 1}, {"au|block", 1, many}, {"##other", 0, many}}); err != nil {
			return err
		}
		if err := o.id(n); err != nil {
			return err
		}
		id, _ := n.attr("id")
		for _, k := range n.kids {
			var err error
			switch {
			case k.cmi("objectives"):
				err = references(k, objectives)
			case k.cmi("au") || k.cmi("block"):
				err = o.item(k, append(slices.Clone(blocks), id), objectives, has)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := o.element(n, []string{"id", "moveOn", "masteryScore", "launchMethod", "activityType"},
		[]step{{"title", 1, 1}, {"description", 1, 1}, {"objectives", 0, 1}, {"url", 1, 1}, {"launchParameters", 0, 1}, {"entitlementKey", 0, 1}, {"##other", 0, many}}); err != nil {
		return err
	}
	if err := o.id(n); err != nil {
		return err
	}
	au := outlineAU{node: n, blocks: blocks, moveOn: MoveOnNotApplicable}
	au.id, _ = n.attr("id")
	if v, ok := n.attr("moveOn"); ok {
		if !slices.Contains(cmi5MoveOns, v) {
			return fmt.Errorf("cmi5.xml: %s: moveOn %q is not a cmi5 rule (%s)", n, v, strings.Join(cmi5MoveOns, ", "))
		}
		au.moveOn = v
	}
	au.launchMethod = "AnyWindow"
	if v, ok := n.attr("launchMethod"); ok {
		if !slices.Contains(cmi5LaunchMethods, v) {
			return fmt.Errorf("cmi5.xml: %s: launchMethod %q is neither AnyWindow nor OwnWindow", n, v)
		}
		au.launchMethod = v
	}
	if v, ok := n.attr("masteryScore"); ok {
		f, err := strconv.ParseFloat(v, 64)
		if !masteryText.MatchString(v) || err != nil {
			return fmt.Errorf("cmi5.xml: %s: masteryScore %q is not a decimal from 0 to 1 such as 0.8 (no sign, exponent, or value above 1)", n, v)
		}
		au.masteryScore = &f
	}
	for _, k := range n.kids {
		switch {
		case k.cmi("objectives"):
			if err := references(k, objectives); err != nil {
				return err
			}
		case k.cmi("launchParameters") || k.cmi("entitlementKey"):
			// The schema takes anything here; Guildhall takes text, as LMS.LaunchData carries it.
			if len(k.attrs) > 0 || len(k.kids) > 0 {
				return fmt.Errorf("cmi5.xml: %s: its %s holds an element or an attribute; Guildhall takes only text there", n, k.name.Local)
			}
			if v := k.text.String(); k.cmi("launchParameters") {
				au.launchParameters = v
			} else {
				au.entitlementKey = strings.Trim(v, xmlSpace) // a key: lines around it are layout
			}
		case k.cmi("url"):
			if len(k.attrs) > 0 || len(k.kids) > 0 {
				return fmt.Errorf("cmi5.xml: %s: its url holds only the address", n)
			}
			// An xs:anyURI: the schema collapses its white space, so lines around it are layout.
			au.url = strings.Trim(k.text.String(), xmlSpace)
			var err error
			if au.external, err = target(au.url, has); err != nil {
				return fmt.Errorf("cmi5.xml: %s: %w", n, err)
			}
		}
	}
	o.aus = append(o.aus, au)
	return nil
}

// target checks an AU's url: a relative URL of a file in the package, whose query is kept as written, or an address of
// its own (external), which Guildhall keeps as written and never fetches. No launch parameter may be set in it.
func target(raw string, has func(string) bool) (external bool, err error) {
	u, err := url.Parse(raw)
	fail := func(format string, args ...any) (bool, error) { return false, fmt.Errorf(format, args...) }
	switch {
	case raw == "" || strings.Trim(raw, xmlSpace) != raw || strings.ContainsAny(raw, "\t\r\n\\"):
		return fail("url %q is empty, or holds a tab, line break or backslash", raw)
	case err != nil:
		return fail("url %q is not a URL: %v", raw, err)
	case (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil && !strings.ContainsAny(raw, xmlSpace):
		external = true
	case u.Scheme != "" || u.Host != "" || strings.HasPrefix(raw, "//") || u.Opaque != "":
		return fail("url %q is neither a file in the package nor an http or https address", raw)
	}
	// The path must be the name of a file as written, with nothing to decode, and no fragment.
	p, query, _ := strings.Cut(raw, "?")
	switch {
	case external:
	case strings.ContainsAny(p, "%") || strings.Contains(raw, "#"):
		return fail("url %q has a percent-escape or a fragment; write the path exactly as the file is named in the package (spaces as they are)", raw)
	case p == "" || strings.HasPrefix(p, "/") || !fs.ValidPath(p):
		return fail("url %q does not name a file inside the package", raw)
	case !has(p):
		return fail("url %q launches %s, which is not a file in the package", raw, p)
	}
	if n := len(auAddress(raw)); n > maxAUAddress {
		return fail("url %q is %d characters once escaped for the web; Guildhall takes at most %d", raw[:min(len(raw), 60)]+"...", n, maxAUAddress)
	}
	for _, kv := range strings.Split(query, "&") {
		k, _, _ := strings.Cut(kv, "=")
		if k, err := url.QueryUnescape(k); err == nil && slices.Contains(launchParams, k) {
			return fail("url %q sets %s, which every launch adds (cmi5 8.1); remove it from the url", raw, k)
		}
	}
	return external, nil
}

// launchParams are the query parameters Guildhall adds to an AU's URL at launch.
var launchParams = []string{"endpoint", "fetch", "actor", "activityId", "registration"}

// wellFormedTag checks a start tag as written for what encoding/xml lets through: every name an XML name with at most
// one colon, and white space before every attribute (it reads a="1"b="2" as two attributes).
func wellFormedTag(tag []byte, t xml.StartElement) error {
	names := []xml.Name{t.Name}
	for _, a := range t.Attr {
		names = append(names, a.Name)
	}
	for _, n := range names {
		for _, part := range []string{n.Space, n.Local} {
			if part != "" && !isNCName(part) || n.Local == "" {
				return fmt.Errorf("<%s> has the name %q, which is not an XML name", t.Name.Local, part)
			}
		}
	}
	quote := byte(0)
	for i := 1; i < len(tag); i++ {
		c := tag[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
			if i+1 < len(tag) && !strings.ContainsRune(xmlSpace+"/>", rune(tag[i+1])) {
				return fmt.Errorf("<%s> has no space between two of its attributes", t.Name.Local)
			}
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		}
	}
	return nil
}

// isNCName says whether s is an XML name without a colon (XML 1.0 fifth edition, Namespaces in XML).
func isNCName(s string) bool {
	for i, r := range s {
		start := r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= 0xC0 && r <= 0xD6 ||
			r >= 0xD8 && r <= 0xF6 || r >= 0xF8 && r <= 0x2FF || r >= 0x370 && r <= 0x37D || r >= 0x37F && r <= 0x1FFF ||
			r >= 0x200C && r <= 0x200D || r >= 0x2070 && r <= 0x218F || r >= 0x2C00 && r <= 0x2FEF ||
			r >= 0x3001 && r <= 0xD7FF || r >= 0xF900 && r <= 0xFDCF || r >= 0xFDF0 && r <= 0xFFFD || r >= 0x10000 && r <= 0xEFFFF
		more := r == '-' || r == '.' || r >= '0' && r <= '9' || r == 0xB7 || r >= 0x300 && r <= 0x36F || r >= 0x203F && r <= 0x2040
		if !start && (i == 0 || !more) {
			return false
		}
	}
	return s != ""
}

// writeCmi5 writes the effective cmi5.xml afresh with encoding/xml from the checked model: only the cmi5 elements and
// their unprefixed attributes, plus xml:lang, with the cmi5 namespace as the default, so no other prefix is ever
// written. Extension elements and attributes of other namespaces, comments and the white space between elements are
// left out (the original in cmi5.zip keeps them); dropped lists the extensions. moveOn sets an AU's moveOn; after adds
// elements after one.
func writeCmi5(root *xnode, moveOn map[*xnode]string, after map[*xnode][]*xnode) (out []byte, dropped []string, err error) {
	var b bytes.Buffer
	b.WriteString(xml.Header)
	enc := xml.NewEncoder(&b)
	enc.Indent("", "  ")
	var write func(n, parent *xnode) error
	write = func(n, parent *xnode) error {
		if n.name.Space != cmi5NS {
			dropped = append(dropped, fmt.Sprintf("the element {%s}%s in %s", n.name.Space, n.name.Local, parent))
			return nil
		}
		start := xml.StartElement{Name: xml.Name{Local: n.name.Local}}
		if parent == nil {
			start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: cmi5NS})
		}
		for _, a := range n.attrs {
			switch {
			case a.Name.Space == "":
				if v, ok := moveOn[n]; ok && a.Name.Local == "moveOn" {
					a.Value = v
				}
				start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: a.Name.Local}, Value: a.Value})
			case a.Name == xml.Name{Space: xmlNS, Local: "lang"}:
				start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "xml:lang"}, Value: a.Value})
			default:
				dropped = append(dropped, fmt.Sprintf("the attribute {%s}%s on %s", a.Name.Space, a.Name.Local, n))
			}
		}
		if err := enc.EncodeToken(start); err != nil {
			return err
		}
		if len(n.kids) == 0 && n.text.Len() > 0 {
			if err := enc.EncodeToken(xml.CharData(n.text.String())); err != nil {
				return err
			}
		}
		for _, k := range n.kids {
			if err := write(k, n); err != nil {
				return err
			}
			for _, extra := range after[k] {
				if err := write(extra, n); err != nil {
					return err
				}
			}
		}
		return enc.EncodeToken(start.End())
	}
	if err := write(root, nil); err != nil {
		return nil, nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), dropped, nil
}

// isXMLChar says whether r is a Char of XML 1.0.
func isXMLChar(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
}
