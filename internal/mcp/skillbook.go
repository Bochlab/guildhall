package mcp

import (
	"cmp"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
)

// The tools for the way through a Work Role: its training, its Skillbook, who is how far, and what teams need.

type (
	readySums struct {
		Organization int64 `json:"organization" about:"the id of an Organization or team; the teams in it are counted too"`
	}
	oneBook struct {
		Role    int64 `json:"work_role" about:"the id of a Work Role at its level, or of a certification"`
		Version int   `json:"version,omitempty" about:"the number of an older version; left out for the one in use, and the one being prepared for who may change it"`
		From    int   `json:"from,omitempty" about:"where to go on, from the last line of a long answer"`
	}
	oneWay struct {
		Role   int64 `json:"work_role" about:"the id of a Work Role at its level, or of a certification"`
		Person int64 `json:"person" about:"the person's id, from list_standings or read_work_role"`
	}
	standings struct {
		Organization int64  `json:"organization" about:"the id of an Organization or team; the people of the teams in it are listed too"`
		Stage        string `json:"stage,omitempty" enum:"role,training,qualified,signing,submitted,certified" about:"only who is there now: role asks nothing of them, signing has the Skillbook open, submitted waits for an Owner"`
		Role         int64  `json:"work_role,omitempty" about:"only in this Work Role or certification"`
		Team         int64  `json:"team,omitempty" about:"only who is in this team or in a team of it"`
		Quiet        int    `json:"quiet_days,omitempty" about:"only who is not certified and for whom nothing happened for so many days"`
		Search       string `json:"search,omitempty" about:"only people with this in their name or email"`
	}
	target struct {
		Team  int64 `json:"team" about:"the id of an Organization or team"`
		Role  int64 `json:"work_role" about:"the id of a Work Role at its level, or of a certification"`
		Needs int   `json:"needs" about:"how many people it needs besides what the teams in it need; 0 takes the number away"`
		Was   int   `json:"was" about:"the number of its own it has now, from read_readiness"`
	}
	training struct {
		Role      int64   `json:"work_role" about:"the id of a Work Role at its level, or of a certification"`
		Path      int64   `json:"path,omitempty" about:"the id of a Path, from list_training; left out for none"`
		Scenarios []int64 `json:"scenarios,omitempty" about:"the ids of the Scenarios to take part in, from list_training; left out for none"`
		BuildsOn  int64   `json:"builds_on,omitempty" about:"for a certification, the Work Role it usually stands on: a hint to whoever certifies"`
		Revision  int64   `json:"revision" about:"from read_work_role"`
	}
	lineChange struct {
		Line     int64   `json:"line,omitempty" about:"the id of the line item to change, from read_skillbook; left out for a new one"`
		Revision int64   `json:"line_revision,omitempty" about:"its revision, from read_skillbook"`
		Section  *string `json:"section,omitempty" about:"what it stands under"`
		Text     *string `json:"text,omitempty" about:"what somebody shows, in Markdown, in words a trainer can judge by"`
		Scenario *int64  `json:"scenario,omitempty" about:"for a line item that is a Simulation, its Scenario's id, from list_training"`
		Means    string  `json:"means,omitempty" enum:"the_same,something_else" about:"needed with new text on a line item that is in use: the_same keeps every signature on it, something_else asks for new ones"`
		TakeOut  string  `json:"take_out,omitempty" enum:"yes" about:"yes takes it out of the Skillbook"`
		Before   *int64  `json:"before,omitempty" about:"the id of the line item of its section it goes in front of; 0 for the end"`
		Reason   string  `json:"reason,omitempty" about:"why, for whoever approves the version; needed once a Skillbook is in use"`
	}
	bookChanges struct {
		Role     int64        `json:"work_role" about:"the id of a Work Role at its level, or of a certification"`
		Version  int64        `json:"version_id" about:"the id of the version you read, from read_skillbook; 0 when there is no Skillbook"`
		Revision int64        `json:"revision" about:"its revision, from read_skillbook; 0 when there is none"`
		About    *string      `json:"about,omitempty" about:"a new text on what the Skillbook is about, in Markdown"`
		Changes  []lineChange `json:"changes" about:"at most 200"`
	}
)

var (
	readinessTool = newTool("read_readiness", "Read what teams have and need", reads, "How many people each team has in each Work Role and certification, ready and on the way, how many it needs, how many are missing and for how many of those there is nobody yet. Sums only, no names. A team counts the teams in it.", readReadiness)
	skillbookTool = newTool("read_skillbook", "Read a Skillbook", reads, "The line items somebody shows a trainer before they are certified in a Work Role or certification, by section, with the ids and revisions suggest_line_items needs.", readSkillbook)
	wayTool       = newTool("read_way", "Read how far somebody is", reads, "One person's way through a Work Role: the training they did, who signed which line item and when, what is open, and every decision.", readWay)
	standingsTool = newTool("list_standings", "List who is how far", reads, "Everybody with a Work Role or certification in an Organization or team, with the stage they are at, how much is done or signed, and since when nothing happened. Whoever waits longest comes first.", listStandings)
	trainingTool  = newTool("list_training", "List what a Work Role can ask for", reads, "The published Paths and the Scenarios a Work Role's training and Skillbook can use, with their ids.", listTraining)

	setTrainingTool = newTool("set_training", "Set the training of a Work Role", adds, "Choose the Path and Simulations of a Work Role. Whoever finishes all of them is Qualified from that day. What people did and the day they became Qualified stay. It replaces the training there is, and opens no Course to anybody.",
		func(ask Ask, in training) (string, error) {
			err := post(ask, id("/api/work-roles/%d/pipeline", in.Role), api.PipelineRequest{PathID: in.Path, ScenarioIDs: append([]int64{}, in.Scenarios...), BuildsOn: in.BuildsOn, Revision: in.Revision}, nil)
			return "The training is set.", err
		})
	suggestTool = newTool("suggest_line_items", "Suggest changes to a Skillbook", adds, "Add, change or take out line items. What you suggest gathers in the next version, and the one in use stays until a person sends that version to be approved and another person approves it. Read the Skillbook first.", suggestItems)
	targetTool  = newTool("set_target", "Set how many a team needs", adds, "Set how many people a team needs in a Work Role. It blocks nothing and is there to look at.",
		func(ask Ask, in target) (string, error) {
			err := post(ask, id("/api/org/%d/targets", in.Team), api.TargetRequest{RoleID: in.Role, Needs: in.Needs, Was: in.Was}, nil)
			return fmt.Sprintf("It needs %d.", in.Needs), err
		})
)

// onTheWay are those who have a Work Role and do not fill a place of it yet.
func onTheWay(l api.ReadyLine) int {
	return l.Role + l.Training + l.Qualified + l.Signing + l.Submitted + l.Certified - l.Ready
}

func readReadiness(ask Ask, in readySums) (string, error) {
	var out api.Readiness
	if err := read(ask, id("/api/org/%d/readiness", in.Organization), &out); err != nil {
		return "", err
	}
	var s strings.Builder
	for i, r := range out.Roles {
		fmt.Fprintf(&s, "%s %d: %s\n", kindOf(r.Kind), r.ID, titled(r.Name, r.Level))
		for _, t := range out.Teams {
			l := t.Counts[i]
			if l.Needs == 0 && l.Ready+onTheWay(l) == 0 {
				continue
			}
			fmt.Fprintf(&s, "  %s %d: ready %d, on the way %d", strings.Join(append(t.Within, t.Name), " / "), t.ID, l.Ready, onTheWay(l))
			if l.Needs > 0 {
				fmt.Fprintf(&s, ", needs %d (of its own %d), missing %d, for %d of them nobody yet", l.Needs, l.Own, l.Missing, l.Missing-l.Coming)
			}
			s.WriteByte('\n')
		}
	}
	return cmp.Or(s.String(), "Nobody has a qualification, and no team needs one."), nil
}

func readSkillbook(ask Ask, in oneBook) (string, error) {
	var s strings.Builder
	if in.Version > 0 {
		var v api.BookVersion
		if err := read(ask, id("/api/work-roles/%d/skillbook/", in.Role)+fmt.Sprint(in.Version), &v); err != nil {
			return "", err
		}
		version(&s, v)
		return piece(s.String(), in.From), nil
	}
	var b api.Skillbook
	if err := read(ask, id("/api/work-roles/%d/skillbook", in.Role), &b); err != nil {
		return "", err
	}
	fmt.Fprintf(&s, "Skillbook of %s %d, %s, in %s\n", kindOf(b.Kind), b.ID, titled(b.Name, b.Level), b.Organization)
	for _, v := range []*api.BookVersion{b.Published, b.Preparing} {
		if v != nil {
			version(&s, *v)
		}
	}
	if b.Published == nil && b.Preparing == nil {
		s.WriteString("It has none yet: version_id 0, revision 0.\n")
	}
	if b.Published != nil && b.Preparing != nil {
		s.WriteString("Suggest on the version being prepared, by its version_id and revision.\n")
	}
	return piece(s.String(), in.From), nil
}

var bookStates = map[string]string{"draft": "being prepared", "review": "waits for a person's approval", "published": "in use", "replaced": "replaced"}

func version(s *strings.Builder, v api.BookVersion) {
	fmt.Fprintf(s, "\nVersion %d, %s: version_id %d, revision %d, line items %d\n", v.Number, bookStates[v.State], v.ID, v.Revision, v.Items)
	if v.Intro != "" {
		fmt.Fprintf(s, "About it: %s\n", v.Intro)
	}
	if i := v.Impact; i != nil {
		fmt.Fprintf(s, "Approving it asks %d people who are partway for %d new signatures in all. %d are certified and stay so.\n", i.Partway, i.Signatures, i.Certified)
	}
	section := "\n"
	for _, l := range v.Lines {
		if l.Section != section {
			section = l.Section
			fmt.Fprintf(s, "%s:\n", cmp.Or(section, "Without a section"))
		}
		fmt.Fprintf(s, "- Line %d, line_revision %d", l.ID, l.Revision)
		if l.Change != "" {
			fmt.Fprintf(s, ", %s", map[string]string{"new": "new", "asks": "asks for something else now", "words": "only the words changed", "moved": "moved", "removed": "taken out"}[l.Change])
			if l.Reason != "" {
				fmt.Fprintf(s, " because: %q", l.Reason)
			}
		}
		s.WriteString(": " + item(l.Scenario, l.Text) + "\n")
	}
}

// item is what a line item asks for.
func item(scenario, text string) string {
	if scenario == "" {
		return text
	}
	return strings.TrimSuffix(fmt.Sprintf("the Simulation %q. %s", scenario, text), " ")
}

func stage(x api.Standing) string {
	s := map[string]string{"role": "has it, and it asks for nothing", "training": "in training", "qualified": "Qualified", "signing": "Skillbook open", "submitted": "waits for an Owner", "certified": "Certified"}[x.Stage]
	if x.Steps > 0 {
		s += fmt.Sprintf(", training %d of %d", x.Done, x.Steps)
	}
	if x.Items > 0 && x.Skillbook != "closed" && x.Skillbook != "requested" {
		s += fmt.Sprintf(", signed %d of %d", x.Signed, x.Items)
	}
	if x.Skillbook == "requested" {
		s += ", asks for the Skillbook"
	}
	if x.QualifiedAt != nil {
		s += ", Qualified " + x.QualifiedAt.UTC().Format(time.DateOnly)
	}
	if x.CertifiedAt != nil {
		s += ", certified " + x.CertifiedAt.UTC().Format(time.DateOnly)
	}
	return s
}

func signed(x api.Signature) string {
	s := x.At.UTC().Format(time.DateOnly) + " by " + cmp.Or(x.ByEmail, "somebody who is gone")
	if x.Simulation != "" {
		s += fmt.Sprintf(" on the run %q", x.Simulation)
	}
	if x.Note != "" {
		s += fmt.Sprintf(", note: %q", x.Note)
	}
	if x.WithdrawnAt != nil {
		s += fmt.Sprintf(", withdrawn %s because: %q", x.WithdrawnAt.UTC().Format(time.DateOnly), x.Reason)
	}
	return s
}

func readWay(ask Ask, in oneWay) (string, error) {
	var w api.RoleWay
	if err := read(ask, id("/api/work-roles/%d/people/", in.Role)+fmt.Sprintf("%d/way", in.Person), &w); err != nil {
		return "", err
	}
	var s strings.Builder
	fmt.Fprintf(&s, "%s in %s %d, %s: ", face(w.Person), kindOf(w.Kind), w.ID, titled(w.Name, w.Level))
	if w.State == "active" {
		s.WriteString(stage(w.Standing) + "\n")
	} else {
		s.WriteString(w.State + "\n")
	}
	for _, x := range w.Pipeline.Steps {
		fmt.Fprintf(&s, "Training, %s %s: %s\n", x.Kind, cmp.Or(x.Title, "a Course you may not see"), strings.ReplaceAll(cmp.Or(x.Status, "not_started"), "_", " "))
	}
	for _, x := range w.Items {
		how := "open"
		if x.Signature != nil {
			how = "signed " + signed(*x.Signature)
		}
		for _, b := range x.Before {
			how += "; before, for what it asked then or withdrawn: " + signed(b)
		}
		fmt.Fprintf(&s, "Line item %d, %s: %s\n", x.ID, how, item(x.Scenario, x.Text))
	}
	for _, e := range w.History {
		fmt.Fprintln(&s, eventLine(e))
	}
	return s.String(), nil
}

func listStandings(ask Ask, in standings) (string, error) {
	var only []string
	if in.Stage != "" {
		only = append(only, "stage:"+in.Stage)
	}
	for _, x := range []struct {
		name string
		id   int64
	}{{"role", in.Role}, {"team", in.Team}, {"quiet", int64(in.Quiet)}} {
		if x.id != 0 {
			only = append(only, fmt.Sprintf("%s:%d", x.name, x.id))
		}
	}
	q := url.Values{"limit": {fmt.Sprint(maxPeople)}, "search": {in.Search}, "only": {strings.Join(only, ",")}}
	var out api.Page[api.PersonStanding]
	if err := read(ask, id("/api/org/%d/standings/page?", in.Organization)+q.Encode(), &out); err != nil {
		return "", err
	}
	var s strings.Builder
	for _, p := range out.Items {
		fmt.Fprintf(&s, "%s, in %s %d, %s: %s. Last change %s\n", face(p.OrgFace), kindOf(p.Role.Kind), p.Role.ID, titled(p.Role.Name, p.Role.Level), stage(p.Standing), p.Since.UTC().Format(time.DateOnly))
	}
	if out.Found > len(out.Items) {
		fmt.Fprintf(&s, "%d more: use stage, work_role, team or search.\n", out.Found-len(out.Items))
	}
	return cmp.Or(s.String(), "Nobody."), nil
}

func listTraining(ask Ask, in from) (string, error) {
	var out api.PipelineChoices
	if err := read(ask, "/api/org/choices", &out); err != nil {
		return "", err
	}
	var s strings.Builder
	for _, p := range out.Paths {
		fmt.Fprintf(&s, "Path %d: %s. Courses: %s\n", p.ID, p.Title, strings.Join(p.Courses, "; "))
	}
	for _, x := range out.Scenarios {
		fmt.Fprintf(&s, "Scenario %d: %s\n", x.ID, x.Name)
	}
	return piece(cmp.Or(s.String(), "No Path is published, and no Scenario can be planned."), in.From), nil
}

func suggestItems(ask Ask, in bookChanges) (string, error) {
	var b api.Skillbook
	if err := read(ask, id("/api/work-roles/%d/skillbook", in.Role), &b); err != nil {
		return "", err
	}
	now := b.Preparing
	if now == nil {
		now = b.Published
	}
	lines := map[int64]api.BookLine{}
	if now != nil {
		for _, l := range now.Lines {
			lines[l.ID] = l
		}
	}
	req := api.BookChanges{VersionID: in.Version, Revision: in.Revision, Intro: in.About, Changes: []api.BookChange{}}
	for _, c := range in.Changes {
		// What is left out stays as it is. The server refuses a line item that is another one than the agent read.
		l, known := lines[c.Line]
		if c.Line != 0 && !known {
			return "", fmt.Errorf("there is no line item %d in this version: read the Skillbook again", c.Line)
		}
		x := api.BookChange{ID: c.Line, Revision: c.Revision, Section: l.Section, Text: l.Text, ScenarioID: l.ScenarioID, Before: c.Before, Reason: c.Reason, Removed: c.TakeOut == "yes", Asks: c.Means == "something_else" || c.Means == "" && l.Change == "asks"}
		if c.Section != nil {
			x.Section = *c.Section
		}
		if c.Scenario != nil {
			x.ScenarioID = *c.Scenario
		}
		if c.Text != nil {
			x.Text = *c.Text
			if known && l.Change != "new" && b.Published != nil && c.Means == "" && x.Text != l.Text {
				return "", fmt.Errorf("say with means whether line item %d still asks for the_same or for something_else: people may have it signed", c.Line)
			}
		}
		req.Changes = append(req.Changes, x)
	}
	err := post(ask, id("/api/work-roles/%d/skillbook/changes", in.Role), req, nil)
	return "It is in the version being prepared. A person looks at it in Org, sends it to be approved, and somebody who changed none of it approves.", err
}
