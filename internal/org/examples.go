package org

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall"
	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/db"
)

// ErrNotEmpty refuses to put examples beside an Organization's own teams.
var ErrNotEmpty = errors.New("examples can only be added to an Organization without teams and qualifications of its own")

// example is a team that comes with Guildhall, as its file in starter/organizations has it. The README there says what each
// key means.
type example struct {
	key                         string
	Name, Description, Category string
	Qualifications              []exampleRole
}

type exampleRole struct {
	Name, Description, Kind string
	Level, Needs            int
	BuildsOn                struct {
		Name  string
		Level int
	} `yaml:"builds_on"`
	Path struct {
		Title   string
		Courses []string
	}
	Simulation struct {
		Course, Unit, Name, Description string
		Minutes                         int32
	}
	Skillbook struct {
		Intro    string
		Sections []struct {
			Title string
			Items []string
		}
	}
}

// examples are all of them, by name.
var examples = readExamples()

func readExamples() []example {
	files, err := fs.Glob(guildhall.Examples, "starter/organizations/*.yml")
	out := []example{}
	for _, name := range files {
		var b []byte
		if b, err = guildhall.Examples.ReadFile(name); err != nil {
			break
		}
		x := example{key: strings.TrimSuffix(path.Base(name), ".yml")}
		d := yaml.NewDecoder(strings.NewReader(string(b)))
		d.KnownFields(true)
		if err = d.Decode(&x); err != nil {
			err = fmt.Errorf("%s: %w", name, err)
			break
		}
		out = append(out, x)
	}
	if err != nil {
		panic(err) // they are part of the program
	}
	return out
}

// Examples says which example teams an Organization can have, which it has, and what Remove would leave.
func (o *Orgs) Examples(ctx context.Context, r Reach, organization int64) (api.OrgExamples, error) {
	out := api.OrgExamples{Items: []api.OrgExample{}}
	q := db.Or(ctx, o.pool)
	teams, offered, err := o.exampleTeams(ctx, q, r, organization)
	if err != nil {
		return out, err
	}
	out.Offered = offered
	for _, x := range examples {
		it := api.OrgExample{Key: x.key, Name: x.Name, Description: x.Description, Qualifications: []string{}, Courses: []string{}, Missing: []string{}}
		for _, w := range x.Qualifications {
			if !slices.Contains(it.Qualifications, w.Name) {
				it.Qualifications = append(it.Qualifications, w.Name)
			}
			for _, slug := range w.Path.Courses {
				it.Courses = append(it.Courses, o.cat.ReadyTitle(slug))
			}
			missing, err := o.cat.Missing(ctx, q, w.Path.Courses)
			if err != nil {
				return out, err
			}
			it.Missing = append(it.Missing, missing...)
			if len(missing) == 0 && w.Simulation.Name != "" {
				it.Simulation = w.Simulation.Name
			}
		}
		if og, ok := teams[x.key]; ok {
			it.TeamID, it.Name = og.ID, og.Name
			if it.Kept, err = o.keeps(ctx, q, og); err != nil {
				return out, err
			}
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// exampleTeams are the examples an Organization has, by their key, and offered whether it has nothing else. Only whoever
// runs the whole Organization asks: a team has no examples.
func (o *Orgs) exampleTeams(ctx context.Context, q *db.Queries, r Reach, organization int64) (teams map[string]db.Organization, offered bool, err error) {
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, false, err
	}
	if !r.Runs(organization) || !slices.ContainsFunc(orgs, func(x db.Organization) bool { return x.ID == organization && !x.ParentID.Valid }) {
		return nil, false, ErrNotFound
	}
	teams, offered = map[string]db.Organization{}, true
	for _, x := range orgs {
		if x.ParentID.Int64 != organization {
			continue
		}
		key, _, is := strings.Cut(x.Example, ":")
		if offered = offered && is; is {
			teams[key] = x
		}
	}
	roles, err := q.ListWorkRoles(ctx, organization)
	return teams, offered && len(roles) == 0, err
}

// AddExamples makes the teams named, with their qualifications, Skillbooks, training and targets, and returns these. Whoever
// adds them belongs to none of them.
func (o *Orgs) AddExamples(ctx context.Context, who Asker, organization int64, req api.ExamplesRequest) (out []api.OrgExample, err error) {
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		teams, offered, err := o.exampleTeams(ctx, q, r, organization)
		if err != nil {
			return err
		}
		if !offered {
			return ErrNotEmpty
		}
		orgs, err := q.ListOrganizations(ctx)
		if err != nil {
			return err
		}
		all, err := o.levels(ctx, q)
		if err != nil {
			return err
		}
		levels := all.in(up(orgs, organization))
		for _, x := range examples {
			if _, there := teams[x.key]; there || !slices.Contains(req.Keys, x.key) {
				continue
			}
			id, err := o.addExample(ctx, q, r, organization, levels, x)
			if err != nil {
				return err
			}
			out = append(out, api.OrgExample{Key: x.key, Name: x.Name, TeamID: id})
		}
		if len(out) == 0 {
			return &TextError{"choose an example that is not there yet"}
		}
		return nil
	})
	return out, err
}

func (o *Orgs) addExample(ctx context.Context, q *db.Queries, r Reach, organization int64, levels []api.RoleName, x example) (int64, error) {
	team, err := q.CreateOrganization(ctx, db.CreateOrganizationParams{ParentID: sql.NullInt64{Int64: organization, Valid: true}, Name: x.Name, Key: strings.ToLower(x.Name), Description: x.Description})
	if err != nil {
		return 0, taken(err)
	}
	type at struct {
		name  string
		level int
	}
	made := map[at]int64{}
	for _, w := range x.Qualifications {
		level := sql.NullInt64{}
		if n := min(w.Level, len(levels)); n > 0 {
			if level = (sql.NullInt64{Int64: levels[n-1].ID, Valid: true}); w.Level > n {
				continue // an Organization with fewer levels has the lower ones
			}
		} else if w.Level > 1 {
			continue // and one without levels has the first
		}
		kind := workRole
		if w.Kind != "" {
			kind = w.Kind
		}
		id, err := q.CreateWorkRole(ctx, db.CreateWorkRoleParams{OrganizationID: team, LevelID: level, Name: w.Name, Key: strings.ToLower(w.Name), Description: w.Description, Category: x.Category, Kind: kind})
		if err != nil {
			return 0, err
		}
		made[at{w.Name, w.Level}] = id
		if err := o.train(ctx, q, team, id, w, made[at{w.BuildsOn.Name, w.BuildsOn.Level}]); err != nil {
			return 0, err
		}
		if err := o.writeBook(ctx, q, r, id, w); err != nil {
			return 0, err
		}
		if w.Needs > 0 {
			if err := q.SetTarget(ctx, db.SetTargetParams{OrganizationID: team, WorkRoleID: id, Needs: int32(w.Needs)}); err != nil {
				return 0, err
			}
		}
	}
	og, err := q.GetOrganization(ctx, team)
	if err != nil {
		return 0, err
	}
	holds, err := o.holds(ctx, q, og)
	if err != nil {
		return 0, err
	}
	return team, q.MarkExample(ctx, db.MarkExampleParams{ID: team, Example: x.key + ":" + holds})
}

// train gives a Work Role of an example its Path and Simulation, when its Courses are Public here, and what it builds on.
func (o *Orgs) train(ctx context.Context, q *db.Queries, team, role int64, w exampleRole, buildsOn int64) error {
	req := api.PipelineRequest{Revision: 1, BuildsOn: buildsOn, ScenarioIDs: []int64{}}
	missing, err := o.cat.Missing(ctx, q, w.Path.Courses)
	if err != nil {
		return err
	}
	if len(w.Path.Courses) > 0 && len(missing) == 0 {
		if req.PathID, err = catalog.ExamplePath(ctx, q, w.Path.Title, w.Path.Courses); err != nil {
			return err
		}
		if err := q.AddExamplePart(ctx, db.AddExamplePartParams{OrganizationID: team, PathID: sql.NullInt64{Int64: req.PathID, Valid: true}}); err != nil {
			return err
		}
		if s := w.Simulation; s.Name != "" {
			id, err := catalog.ExampleScenario(ctx, q, s.Course, api.Scenario{Name: s.Name, Description: s.Description, Unit: s.Unit, Minutes: s.Minutes})
			if err != nil {
				return err
			}
			if id != 0 {
				req.ScenarioIDs = append(req.ScenarioIDs, id)
				if err := q.AddExamplePart(ctx, db.AddExamplePartParams{OrganizationID: team, ScenarioID: sql.NullInt64{Int64: id, Valid: true}}); err != nil {
					return err
				}
			}
		}
	}
	if req.PathID == 0 && req.BuildsOn == 0 {
		return nil
	}
	at, err := q.GetWorkRole(ctx, role)
	if err != nil {
		return err
	}
	_, err = catalog.SetPipeline(ctx, q, at, req)
	return err
}

// writeBook publishes the Skillbook of an example as version 1. Its text is reviewed where Guildhall is built, so the press of
// whoever adds it is enough; each later version goes the usual way.
func (o *Orgs) writeBook(ctx context.Context, q *db.Queries, r Reach, role int64, w exampleRole) error {
	intro, err := text("The introduction", w.Skillbook.Intro, maxIntro, false)
	if err != nil {
		return err
	}
	p := preparing{q: q, role: role, by: r.ID}
	if p.version, err = q.PrepareBook(ctx, db.PrepareBookParams{WorkRoleID: role, Number: 1, Intro: intro}); err != nil {
		return err
	}
	for _, s := range w.Skillbook.Sections {
		for _, line := range s.Items {
			if err := p.change(ctx, api.BookChange{Section: s.Title, Text: line}); err != nil {
				return err
			}
		}
	}
	for i, l := range p.lines {
		if err := q.PlaceBookLine(ctx, db.PlaceBookLineParams{VersionID: p.version, ItemID: l.ItemID, Position: int32(i + 1)}); err != nil {
			return err
		}
	}
	now, by := db.At(clock.Now()), sql.NullInt64{Int64: r.ID, Valid: true}
	if _, err := q.MoveBook(ctx, db.MoveBookParams{ID: p.version, Base: 1, Was: draft, State: review, SentAt: now, SentBy: by}); err != nil {
		return err
	}
	n, err := q.PublishBook(ctx, db.PublishBookParams{ID: p.version, Base: 2, At: now, ByID: by})
	if err == nil && n == 0 {
		err = ErrChanged
	}
	return err
}

// holds is a short digest of all an Owner can change in a team: its name, the teams in it, its qualifications with their
// training and Skillbooks, and the targets for these. Another one than when an example was made says that it was changed.
func (o *Orgs) holds(ctx context.Context, q *db.Queries, og db.Organization) (string, error) {
	h := sha256.New()
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return "", err
	}
	_, _ = fmt.Fprintf(h, "%q %q %d\n", og.Name, og.Description, len(within(orgs, og.ID)))
	roles, err := q.ListWorkRoles(ctx, og.ID)
	if err != nil {
		return "", err
	}
	slices.SortFunc(roles, func(a, b db.WorkRole) int { return int(a.ID - b.ID) })
	scenarios, err := q.PipelineScenarios(ctx, 0)
	if err != nil {
		return "", err
	}
	targets, err := q.ListTargets(ctx)
	if err != nil {
		return "", err
	}
	for _, w := range roles {
		_, _ = fmt.Fprintf(h, "role %d %q %q %q %q %d %t %d %d\n", w.ID, w.Name, w.Description, w.Category, w.Kind, w.LevelID.Int64, w.ArchivedAt.Valid, w.PathID.Int64, w.BuildsOn.Int64)
		for _, x := range scenarios {
			if x.WorkRoleID == w.ID {
				_, _ = fmt.Fprintln(h, "scenario", x.ScenarioID)
			}
		}
		for _, t := range targets {
			if t.WorkRoleID == w.ID {
				_, _ = fmt.Fprintln(h, "target", t.OrganizationID, t.Needs)
			}
		}
		versions, err := q.BookVersions(ctx, w.ID)
		if err != nil {
			return "", err
		}
		for _, v := range versions { // one that was published never changes, and a change of it is a version
			_, _ = fmt.Fprintln(h, "version", v.ID)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// keeps is why Remove examples leaves a team, or nothing. What a person has or did in it comes first, and then what an Owner
// made of it.
func (o *Orgs) keeps(ctx context.Context, q *db.Queries, og db.Organization) (string, error) {
	members, err := q.ListOrganizationPeople(ctx, og.ID)
	if err != nil {
		return "", err
	}
	if n := len(members); n == 1 {
		return "One person belongs to it.", nil
	} else if n > 1 {
		return fmt.Sprintf("%d people belong to it.", n), nil
	}
	held, err := q.ListRolePeople(ctx, og.ID)
	if err != nil {
		return "", err
	}
	if len(held) > 0 {
		return "Somebody has, had or asked for a Work Role in it, and that is part of their record.", nil
	}
	used, err := q.TeamsInUse(ctx)
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(used, func(x db.TeamsInUseRow) bool { return x.OrganizationID == og.ID }); i >= 0 {
		if used[i].Kind == "class" {
			return "A Class belongs to it.", nil
		}
		return "Its trainers run a Simulation.", nil
	}
	mine, err := q.ListWorkRoles(ctx, og.ID)
	if err != nil {
		return "", err
	}
	all, err := q.ListWorkRoles(ctx, 0)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(all, func(w db.WorkRole) bool {
		return w.OrganizationID != og.ID && w.BuildsOn.Valid && slices.ContainsFunc(mine, func(x db.WorkRole) bool { return x.ID == w.BuildsOn.Int64 })
	}) {
		return "A certification of another team builds on a Work Role in it.", nil
	}
	now, err := o.holds(ctx, q, og)
	if _, was, _ := strings.Cut(og.Example, ":"); err == nil && now != was {
		return "It was changed here, so it is yours now. Retire it under Teams when you no longer need it.", nil
	}
	return "", err
}

// RemoveExamples deletes the example teams named that nobody joined and nobody changed, with what only they used, and says
// which it kept and why. Each is looked at again now, whatever the page showed.
func (o *Orgs) RemoveExamples(ctx context.Context, who Asker, organization int64, req api.ExamplesRequest) (api.ExamplesRemoved, error) {
	out := api.ExamplesRemoved{Removed: []string{}, Kept: []api.OrgExample{}}
	err := o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		teams, _, err := o.exampleTeams(ctx, q, r, organization)
		if err != nil {
			return err
		}
		for _, x := range examples {
			og, there := teams[x.key]
			if !there || !slices.Contains(req.Keys, x.key) {
				continue
			}
			why, err := o.keeps(ctx, q, og)
			if err != nil {
				return err
			}
			if why != "" {
				out.Kept = append(out.Kept, api.OrgExample{Key: x.key, Name: og.Name, TeamID: og.ID, Kept: why})
				continue
			}
			if err := o.dropExample(ctx, q, og.ID); err != nil {
				return err
			}
			out.Removed = append(out.Removed, og.Name)
		}
		return nil
	})
	return out, err
}

// dropExample deletes a team that keeps found nothing in. The database refuses it, and with it all of this, when somebody has
// a place, a signature or a history in one of its Work Roles.
func (o *Orgs) dropExample(ctx context.Context, q *db.Queries, id int64) error {
	roles, err := q.ListWorkRoles(ctx, id)
	if err != nil {
		return err
	}
	for _, w := range roles {
		if err := q.DropSkillbooks(ctx, w.ID); err != nil {
			return err
		}
		if err := q.DropLooseItems(ctx, w.ID); err != nil {
			return err
		}
		if _, err := q.DropWorkRole(ctx, w.ID); err != nil {
			return err
		}
	}
	parts, err := q.ListExampleParts(ctx)
	if err != nil {
		return err
	}
	if n, err := q.DropExample(ctx, id); err != nil {
		return err
	} else if n == 0 {
		return ErrChanged
	}
	for _, x := range parts {
		switch {
		case x.OrganizationID != id:
		case x.PathID.Valid:
			err = q.DropUnusedPath(ctx, x.PathID.Int64)
		case x.ScenarioID.Valid:
			err = q.DropUnusedScenario(ctx, x.ScenarioID.Int64)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
