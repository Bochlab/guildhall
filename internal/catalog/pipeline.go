package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/db"
)

// Ways reads the pipelines of Work Roles: their steps, and how far people are in them. It gives nobody access, and names a
// Course only to a reader who may see it.
type Ways struct {
	proj      *projection
	reads     access
	paths     map[int64]*api.StudyPath // nil for one that is hidden now
	scenarios map[int64]db.Scenario
	of        map[int64][]int64              // the Scenarios of each Work Role
	runs      map[[2]int64][]api.PipelineRun // by person and the first revision of a Scenario, the last run first
	gone      map[int64]bool                 // the Scenarios of a pipeline that cannot be scheduled any more
}

// Ways reads what whoever reads may see of all pipelines, and how far one person is in them, or with 0 everybody.
func (c *Catalog) Ways(ctx context.Context, reader Viewer, person int64) (*Ways, error) {
	q := db.Or(ctx, c.pool)
	w, err := readWays(ctx, q, person, reader.Today)
	if err != nil {
		return nil, err
	}
	w.reads, err = c.accessWithCampaignRecords(ctx, reader, false)
	return w, err
}

func readWays(ctx context.Context, q *db.Queries, person int64, today string) (*Ways, error) {
	w := &Ways{paths: map[int64]*api.StudyPath{}, scenarios: map[int64]db.Scenario{}, of: map[int64][]int64{}, runs: map[[2]int64][]api.PipelineRun{}, gone: map[int64]bool{}}
	paths, err := q.StudyPaths(ctx)
	if err != nil {
		return nil, err
	}
	for _, x := range paths {
		w.paths[x.ID] = nil
		if x.PublishedAt.Valid {
			w.paths[x.ID] = &api.StudyPath{}
			if err := json.Unmarshal([]byte(x.Published), w.paths[x.ID]); err != nil {
				return nil, err
			}
		}
	}
	all, err := q.ListScenarios(ctx)
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		w.scenarios[x.ID] = x
	}
	steps, err := q.PipelineScenarios(ctx, 0)
	if err != nil {
		return nil, err
	}
	for _, x := range steps {
		w.of[x.WorkRoleID] = append(w.of[x.WorkRoleID], x.ScenarioID)
		if _, known := w.gone[x.ScenarioID]; !known {
			_, err := scenarioTarget(ctx, q, w.scenarios[x.ScenarioID])
			if err != nil && !errors.Is(err, ErrScenario) {
				return nil, err
			}
			w.gone[x.ScenarioID] = err != nil
		}
	}
	runs, err := q.ListPersonRuns(ctx, person)
	if err != nil {
		return nil, err
	}
	for _, x := range runs {
		k := [2]int64{x.PersonID, w.first(x.ScenarioID)}
		r := api.PipelineRun{ID: x.SimulationID, ScenarioID: x.ScenarioID, Name: x.Name, State: x.State, StartsAt: x.StartsAt.Time, Took: x.LastRange != 0}
		if x.ApprovedAt.Valid {
			r.ApprovedAt = &x.ApprovedAt.Time
		}
		w.runs[k] = append(w.runs[k], r)
	}
	w.proj, err = project(ctx, q, person, today)
	return w, err
}

// first is the first revision of a Scenario: a run of any revision counts for all of them.
func (w *Ways) first(scenario int64) int64 {
	for seen := 0; seen < len(w.scenarios); seen++ {
		x, ok := w.scenarios[scenario]
		if !ok || x.Previous == 0 {
			break
		}
		scenario = x.Previous
	}
	return scenario
}

// Runs are the Simulations of a Scenario that a person took part in, the last first.
func (w *Ways) Runs(person, scenario int64) []api.PipelineRun {
	return w.runs[[2]int64{person, w.first(scenario)}]
}

// Run is one Simulation a person took part in, or nil.
func (w *Ways) Run(person, simulation int64) *api.PipelineRun {
	for k, runs := range w.runs {
		for i := range runs {
			if k[0] == person && runs[i].ID == simulation {
				return &runs[i]
			}
		}
	}
	return nil
}

// Scenario is the name of a Scenario.
func (w *Ways) Scenario(id int64) string { return w.scenarios[id].Name }

// Same reports whether two Scenarios are revisions of one.
func (w *Ways) Same(a, b int64) bool { return w.first(a) == w.first(b) }

// Asks reports whether a Work Role has a pipeline.
func (w *Ways) Asks(role db.WorkRole) bool { return role.PathID.Valid || len(w.of[role.ID]) > 0 }

// Pipeline is what a Work Role asks before Qualified, as whoever reads may see it, with what nobody can begin now.
func (w *Ways) Pipeline(role db.WorkRole) api.Pipeline {
	out := api.Pipeline{PathID: role.PathID.Int64, Steps: []api.PipelineStep{}}
	path := w.paths[role.PathID.Int64]
	if out.Hidden = role.PathID.Valid && path == nil; path != nil {
		named := true
		for _, slug := range path.Courses {
			s := api.PipelineStep{Kind: "course"}
			if s.Blocked = w.blocked(slug); w.reads.see("course", slug) {
				s.Slug, s.Title = slug, w.proj.face[slug].Title
			} else {
				named = false
			}
			out.Steps = append(out.Steps, s)
		}
		if named {
			out.Path = path.Title
		}
	}
	for _, id := range w.of[role.ID] {
		s := api.PipelineStep{Kind: "simulation", ScenarioID: id, Title: w.scenarios[id].Name}
		if w.gone[id] {
			s.Blocked = "Its release is not in use any more, so nobody can schedule it."
		}
		out.Steps = append(out.Steps, s)
	}
	return out
}

// blocked says why nobody new can do a Course of a Path now, and is empty when they can.
func (w *Ways) blocked(slug string) string {
	switch face, ok := w.proj.face[slug]; {
	case !ok || face.Status != "approved":
		return "It was retired, so nobody new can start it."
	case face.Style == "exam":
		return "It is an Exam now, which a Path cannot count."
	case !slices.Contains(w.reads.publicCourses, slug):
		return "It became Private: only whoever is given it in a Class or Campaign can take it."
	}
	return ""
}

// Among is the pipeline of a Work Role with who of some people has done each step.
func (w *Ways) Among(role db.WorkRole, people []int64) api.Pipeline {
	out := w.Pipeline(role)
	for _, p := range people {
		for i, st := range w.standing(role, p) {
			if st.status == "passed" {
				out.Steps[i].Has = append(out.Steps[i].Has, p)
			}
		}
	}
	return out
}

// Of is the pipeline of a Work Role with how far one person is in it.
func (w *Ways) Of(role db.WorkRole, person int64) api.Pipeline {
	out := w.Pipeline(role)
	for i, st := range w.standing(role, person) {
		s := &out.Steps[i]
		if s.Status, s.At = st.status, st.at; s.Status == "passed" {
			s.Blocked = ""
		}
		if s.Kind == "simulation" {
			s.Runs = w.Runs(person, s.ScenarioID)
		}
	}
	return out
}

// reached is how far a person is in one step: not_started, in_progress or passed.
type reached struct {
	status string
	at     *time.Time
}

// standing is how far a person is in each step, in the order of Pipeline.
func (w *Ways) standing(role db.WorkRole, person int64) []reached {
	out := []reached{}
	if path := w.paths[role.PathID.Int64]; path != nil {
		for _, slug := range path.Courses {
			st := w.proj.measure(taker{person, slug}, 0)
			if s := (reached{st.Status, st.PassedAt}); st.version.Style == "exam" {
				out = append(out, reached{status: "not_started"})
			} else {
				out = append(out, s)
			}
		}
	}
	for _, id := range w.of[role.ID] {
		s := reached{status: "not_started"}
		for _, r := range w.Runs(person, id) {
			if s.status = "in_progress"; r.ApprovedAt != nil {
				s = reached{"passed", r.ApprovedAt}
				break
			}
		}
		out = append(out, s)
	}
	return out
}

// Done counts the steps of a pipeline a person has done.
func (w *Ways) Done(role db.WorkRole, person int64) (done, of int) {
	steps := w.standing(role, person)
	for _, s := range steps {
		if s.status == "passed" {
			done++
		}
	}
	return done, len(steps)
}

// whole reports whether a person has done all of a pipeline. Nobody finishes one whose Path is hidden.
func (w *Ways) whole(role db.WorkRole, person int64) bool {
	done, of := w.Done(role, person)
	return of > 0 && done == of && !(role.PathID.Valid && w.paths[role.PathID.Int64] == nil)
}

// RecordQualified keeps the day somebody finished the pipeline of a Work Role they are in, once: for one person or with 0
// for all, in one Work Role or with 0 in all. It asks for what they have done, wherever they did it. In a Tx.
func RecordQualified(ctx context.Context, q *db.Queries, person, role int64) error {
	rows, err := q.Unqualified(ctx, db.UnqualifiedParams{PersonID: person, WorkRoleID: role})
	if err != nil || len(rows) == 0 {
		return err
	}
	w, err := readWays(ctx, q, person, localDay())
	if err != nil {
		return err
	}
	roles, err := q.ListWorkRoles(ctx, 0)
	if err != nil {
		return err
	}
	at := db.At(clock.Now())
	for _, x := range rows {
		i := slices.IndexFunc(roles, func(r db.WorkRole) bool { return r.ID == x.WorkRoleID })
		if !w.whole(roles[i], x.PersonID) {
			continue
		}
		if n, err := q.Qualify(ctx, db.QualifyParams{ID: x.ID, At: at}); err != nil {
			return err
		} else if n == 0 {
			continue
		}
		if err := q.AddRoleEvent(ctx, db.AddRoleEventParams{RolePersonID: x.ID, Kind: "qualified", At: at}); err != nil {
			return err
		}
	}
	return nil
}

// ErrPipeline refuses a step that is not there to choose.
var ErrPipeline = errors.New("choose a published Path and Scenarios that can be scheduled")

// Schedulable refuses a Scenario that nobody can schedule.
func Schedulable(ctx context.Context, q *db.Queries, scenario int64) error {
	sc, err := q.GetScenario(ctx, scenario)
	if err != nil {
		return db.NoRow(err, ErrPipeline)
	}
	if _, err := scenarioTarget(ctx, q, sc); errors.Is(err, ErrScenario) {
		return ErrPipeline
	} else {
		return err
	}
}

// SetPipeline gives a Work Role its pipeline and, for a certification, the Work Role it usually stands on. Whoever finished
// it already is Qualified now. A Path or Scenario it had may stay, whatever became of it. In a Tx.
func SetPipeline(ctx context.Context, q *db.Queries, role db.WorkRole, req api.PipelineRequest) (changed bool, err error) {
	if req.PathID != 0 && req.PathID != role.PathID.Int64 {
		paths, err := q.StudyPaths(ctx)
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(paths, func(p db.StudyPath) bool { return p.ID == req.PathID && p.PublishedAt.Valid }) {
			return false, ErrPipeline
		}
	}
	had, err := q.PipelineScenarios(ctx, role.ID)
	if err != nil {
		return false, err
	}
	for _, id := range req.ScenarioIDs {
		if slices.ContainsFunc(had, func(x db.WorkRoleScenario) bool { return x.ScenarioID == id }) {
			continue
		}
		if err := Schedulable(ctx, q, id); err != nil {
			return false, err
		}
	}
	n, err := q.SetPipeline(ctx, db.SetPipelineParams{ID: role.ID, Base: req.Revision, PathID: some(req.PathID), BuildsOn: some(req.BuildsOn)})
	if err != nil || n == 0 {
		return false, err
	}
	if err := q.ClearPipelineScenarios(ctx, role.ID); err != nil {
		return false, err
	}
	for _, id := range req.ScenarioIDs {
		if err := q.AddPipelineScenario(ctx, db.AddPipelineScenarioParams{WorkRoleID: role.ID, ScenarioID: id}); err != nil {
			return false, err
		}
	}
	return true, RecordQualified(ctx, q, 0, role.ID)
}

// PipelineChoices are the Paths and Scenarios a pipeline can have, as whoever reads may see them: a Path with a Course they
// may not see is not among them, and a Scenario says nothing of the Course it comes from.
func (c *Catalog) PipelineChoices(ctx context.Context, reader Viewer) (api.PipelineChoices, error) {
	q := db.Or(ctx, c.pool)
	out := api.PipelineChoices{Paths: []api.PathChoice{}, Scenarios: []api.RoleName{}}
	acc, err := c.accessWithCampaignRecords(ctx, reader, false)
	if err != nil {
		return out, err
	}
	w, err := readWays(ctx, q, reader.ID, reader.Today)
	if err != nil {
		return out, err
	}
	w.reads = acc
	for id, p := range w.paths {
		if p == nil || slices.ContainsFunc(p.Courses, func(s string) bool { return !acc.see("course", s) }) {
			continue
		}
		x := api.PathChoice{ID: id, Title: p.Title, Courses: []string{}}
		for _, slug := range p.Courses {
			x.Courses = append(x.Courses, w.proj.face[slug].Title)
		}
		out.Paths = append(out.Paths, x)
	}
	slices.SortFunc(out.Paths, func(a, b api.PathChoice) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	newer := map[int64]bool{}
	for _, x := range w.scenarios {
		newer[x.Previous] = true
	}
	for id, x := range w.scenarios {
		if newer[id] {
			continue
		}
		if _, err := scenarioTarget(ctx, q, x); errors.Is(err, ErrScenario) {
			continue
		} else if err != nil {
			return out, err
		}
		out.Scenarios = append(out.Scenarios, api.RoleName{ID: id, Name: x.Name})
	}
	slices.SortFunc(out.Scenarios, func(a, b api.RoleName) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// ErrApprove refuses to approve what nobody did, and ErrApproveSelf what one did oneself.
var (
	ErrApprove     = errors.New("this cannot be approved: they had no Range in this Simulation, it has not started, or it changed meanwhile")
	ErrApproveSelf = errors.New("nobody approves their own part: ask somebody else who runs it")
)

// ApproveSeat approves what a participant did in a Simulation, or takes that back, by whoever runs it and never themself. It
// counts for each pipeline with that Scenario, and somebody who is Qualified by it stays so.
func (c *Catalog) ApproveSeat(ctx context.Context, actor Ask, id, person int64, approve bool) (who db.Person, err error) {
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		q := db.New(tx)
		l, err := actor(ctx)
		if err != nil {
			return err
		}
		runs, err := RunsOf(ctx, q, l, id)
		switch {
		case err != nil:
			return err
		case !runs.Has(id):
			return ErrSimulation
		case person == l.ID:
			return ErrApproveSelf
		}
		if who, err = q.GetPerson(ctx, person); err != nil {
			return db.NoRow(err, ErrApprove)
		}
		args := db.ApproveSeatParams{SimulationID: id, PersonID: person, Fresh: approve}
		if approve {
			args.ApprovedAt, args.ApprovedBy = db.At(clock.Now()), sql.NullInt64{Int64: l.ID, Valid: true}
		}
		if n, err := q.ApproveSeat(ctx, args); err != nil {
			return fmt.Errorf("approve a part: %w", err)
		} else if n == 0 {
			return ErrApprove
		}
		return RecordQualified(ctx, q, person, 0)
	})
	return who, err
}
