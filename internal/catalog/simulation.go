package catalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

var ErrSimulation = errors.New("This Simulation changed or is unavailable. Refresh and check the roster and released content.")
var ErrScenario = errors.New("Choose an approved Range design, Course Lab or CTF activity, a name, and a description.")
var ErrRoster = errors.New("Choose a start time and active participants. Refresh the roster if an account changed.")

func simulationText(name, description string) bool {
	return strings.TrimSpace(name) != "" && len(name) <= 160 && strings.TrimSpace(description) != "" && len(description) <= 8000 && !strings.ContainsAny(name, "\r\n\x00") && !strings.ContainsRune(description, 0)
}

func gradedStyle(style string) bool { return style == "course" || style == "ctf" }

// Only public prompts cross the boundary. Commands, expected values and
// solutions stay in the release and instructor guide.
func exercise(u api.CourseUnit) *api.SimulationTask {
	task := &api.SimulationTask{Title: u.Title, PassMark: u.PassMark}
	for _, k := range u.Checks {
		task.Checks = append(task.Checks, api.LearnCheck{Key: k.Key, Kind: k.Kind, Description: k.Description, Points: k.Points, Required: k.Required})
	}
	return task
}

// Resolve the approved pair again when scheduling and when the seat is reserved.
// A scenario never follows a replacement release automatically.
func scenarioTarget(ctx context.Context, q *db.Queries, sc db.Scenario) (api.Scenario, error) {
	out := api.Scenario{Previous: sc.Previous, Minutes: sc.Minutes, Rules: sc.Rules, Resources: sc.Resources, ID: sc.ID, Name: sc.Name, Description: sc.Description, BlueprintID: sc.BlueprintID, CourseID: sc.CourseID, Unit: sc.Unit}
	b, err := q.GetBlueprint(ctx, sc.BlueprintID)
	if err != nil {
		return out, db.NoRow(err, ErrScenario)
	}
	out.Target = b.Name + " · " + b.Version
	if sc.CourseID != 0 {
		co, err := q.GetCourse(ctx, sc.CourseID)
		if err != nil {
			return out, db.NoRow(err, ErrScenario)
		}
		if !gradedStyle(co.Style) || co.Status != "approved" {
			return out, ErrScenario
		}
		unit, err := FindUnit(co.Units, sc.Unit)
		if err != nil {
			return out, ErrScenario
		}
		pinned, err := q.CourseDesign(ctx, db.CourseDesignParams{CourseID: co.ID, Slug: unit.Blueprint})
		if err != nil {
			return out, db.NoRow(err, ErrScenario)
		}
		if pinned.ID != b.ID || !b.ApprovedAt.Valid {
			return out, ErrScenario
		}
		if len(unit.Checks) == 0 {
			return out, ErrScenario
		}
		out.Style = co.Style
		if sc.ID == 0 {
			out.Minutes = int32(unit.Minutes)
			if co.Slug == "network-basics" && unit.Key == "three-faults" && unit.Blueprint == "small-network" && unit.PassMark == 1 && unit.Minutes == 45 && len(unit.Checks) == 7 {
				out.Pilot = true
				for _, item := range guideItems(co.Slug, []api.CourseUnit{unit}) {
					if item.Solution == "" {
						out.Pilot = false
					}
				}
			}
		}
		out.Task = exercise(unit)
		out.Target = fmt.Sprintf("%s v%d · %s · %s · %s", co.Title, co.Version, unit.Title, b.Name, b.Version)
	} else if b.Status != "approved" || sc.Unit != "" {
		return out, ErrScenario
	}
	vms, _, err := Network(b.RangeConfig, nil)
	if err != nil {
		return out, err
	}
	out.VMs = len(vms)
	out.RAM, err = RAMGB(b.RangeConfig)
	return out, err
}

func (c *Catalog) ScenarioChoices(ctx context.Context) ([]api.Scenario, error) {
	q := db.Or(ctx, c.pool)
	bs, err := q.ListBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	cs, err := q.ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.Scenario{}
	for _, b := range bs {
		if b.Status != "approved" {
			continue
		}
		target, err := scenarioTarget(ctx, q, db.Scenario{BlueprintID: b.ID})
		if err != nil {
			return nil, err
		}
		out = append(out, target)
	}
	for _, co := range cs {
		if co.Status != "approved" || !gradedStyle(co.Style) {
			continue
		}
		us, err := units(co)
		if err != nil {
			return nil, err
		}
		for _, u := range us {
			if u.Kind != KindRange || len(u.Checks) == 0 {
				continue
			}
			b, err := q.CourseDesign(ctx, db.CourseDesignParams{CourseID: co.ID, Slug: u.Blueprint})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			target, err := scenarioTarget(ctx, q, db.Scenario{BlueprintID: b.ID, CourseID: co.ID, Unit: u.Key})
			if err != nil {
				return nil, err
			}
			out = append(out, target)
		}
	}
	return out, nil
}

func (c *Catalog) Scenarios(ctx context.Context) ([]api.Scenario, error) {
	q := db.Or(ctx, c.pool)
	all, err := q.ListScenarios(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.Scenario{}
	for _, sc := range all {
		item, err := scenarioTarget(ctx, q, sc)
		if errors.Is(err, ErrScenario) {
			item.Target = "Release unavailable"
			item.VMs = 0
		} else if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}
func (c *Catalog) NewScenario(ctx context.Context, x api.Scenario) (int64, error) {
	if !simulationText(x.Name, x.Description) || x.Minutes < 0 || len(x.Rules) > 4000 || len(x.Resources) > 4000 || strings.ContainsRune(x.Rules+x.Resources, 0) {
		return 0, ErrScenario
	}
	var id int64
	err := c.pool.Write(ctx, func(q *db.Queries) (err error) {
		id, err = newScenario(ctx, q, x)
		return err
	})
	return id, err
}

// newScenario makes one in a Tx.
func newScenario(ctx context.Context, q *db.Queries, x api.Scenario) (int64, error) {
	if _, err := scenarioTarget(ctx, q, db.Scenario{BlueprintID: x.BlueprintID, CourseID: x.CourseID, Unit: x.Unit}); err != nil {
		return 0, err
	}
	if x.Previous != 0 {
		if _, err := q.GetScenario(ctx, x.Previous); err != nil {
			return 0, db.NoRow(err, ErrScenario)
		}
	}
	args := db.CreateScenarioParams{Name: x.Name, Description: x.Description, BlueprintID: x.BlueprintID, CourseID: x.CourseID, Unit: x.Unit, Previous: x.Previous, Minutes: x.Minutes, Rules: x.Rules, Resources: x.Resources}
	if x.CourseID != 0 {
		co, err := q.GetCourse(ctx, x.CourseID)
		if err != nil {
			return 0, err
		}
		u, err := FindUnit(co.Units, x.Unit)
		if err != nil {
			return 0, err
		}
		notes, err := q.GuideNotes(ctx, x.CourseID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		b, err := json.Marshal(api.InstructorGuide{Revision: notes.Revision, Notes: notes.Notes, Items: guideItems(co.Slug, []api.CourseUnit{u})})
		if err != nil {
			return 0, err
		}
		args.Guide = string(b)
	}
	return q.CreateScenario(ctx, args)
}

func eligible(p db.Person) bool {
	return !p.Disabled && !p.Deleting && !p.LmsID.Valid && len(p.InviteHash) == 0
}

// Pickable is everybody a page of Teach may choose people from, with why somebody cannot be.
func (c *Catalog) Pickable(ctx context.Context) ([]api.PickPerson, error) {
	q := db.Or(ctx, c.pool)
	people, err := q.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := classNames(ctx, q)
	if err != nil {
		return nil, err
	}
	in, err := readMembers(ctx, q)
	if err != nil {
		return nil, err
	}
	belongs, err := q.ListOrganizationPeople(ctx, 0)
	if err != nil {
		return nil, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	of := map[int64][]string{}
	for _, o := range orgs { // by name
		for _, m := range belongs {
			if m.OrganizationID == o.ID && !o.RetiredAt.Valid {
				of[m.ID] = append(of[m.ID], o.Name)
			}
		}
	}
	out := []api.PickPerson{}
	for _, p := range people {
		out = append(out, api.PickPerson{ID: p.ID, Email: p.Email, Name: p.Name, Avatar: p.Avatar, Classes: in.names(p.ID, groups), Organizations: append([]string{}, of[p.ID]...),
			Staff: p.IsAdmin || p.IsInstructor || p.IsAuthor, Why: whyNot(p), Invited: whyNot(p) == unusedInvite})
	}
	return out, nil
}

// whyNot is why nobody can choose p for anything, or "".
func whyNot(p db.Person) string {
	switch {
	case p.Deleting:
		return "Being deleted"
	case p.Disabled:
		return "Disabled"
	case p.LmsID.Valid:
		return "Comes from another LMS"
	case len(p.InviteHash) > 0:
		return unusedInvite
	}
	return ""
}

const unusedInvite = "Has not used the invite yet"

// Schedule makes a Simulation of a Scenario for people, which who may run. Whoever schedules it leads it and may always run it.
func (c *Catalog) Schedule(ctx context.Context, ask Ask, x api.Simulation, people []int64, who api.RunnersRequest) (int64, api.SimulationRunners, error) {
	var out api.SimulationRunners
	if len(people) == 0 || x.StartsAt.IsZero() {
		return 0, out, ErrRoster
	}
	var id int64
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		q := db.New(tx)
		l, err := ask(ctx)
		if err != nil || !maySchedule(l) {
			return ErrSimulation
		}
		sc, err := q.GetScenario(ctx, x.ScenarioID)
		if err != nil {
			return db.NoRow(err, ErrScenario)
		}
		if _, err = scenarioTarget(ctx, q, sc); err != nil {
			return err
		}
		if x.Description == "" {
			x.Description = sc.Description
		}
		if !simulationText(x.Name, x.Description) {
			return ErrScenario
		}
		id, err = q.ScheduleSimulation(ctx, db.ScheduleSimulationParams{ScenarioID: sc.ID, Name: x.Name, Description: x.Description, StartsAt: db.At(x.StartsAt.UTC())})
		if err != nil {
			return err
		}
		seen := map[int64]bool{}
		for _, person := range people {
			if seen[person] {
				continue
			}
			seen[person] = true
			if err := invite(ctx, q, person); err != nil {
				return err
			}
			if err = q.AddSeat(ctx, db.AddSeatParams{SimulationID: id, PersonID: person}); err != nil {
				return err
			}
		}
		sim, err := q.GetSimulation(ctx, id)
		if err != nil {
			return err
		}
		out, err = choose(ctx, q, l, sim, who, out, true, people)
		return err
	})
	return id, out, err
}

// invite checks that a person can take part.
func invite(ctx context.Context, q *db.Queries, person int64) error {
	p, err := q.GetPerson(ctx, person)
	if err == nil && !eligible(p) {
		err = ErrRoster
	}
	return db.NoRow(err, ErrRoster)
}

// Readiness is the recorded deployment state. Machine connectivity is a separate check.
func readiness(r db.SimulationRosterRow) string {
	if r.Unavailable {
		return "unknown"
	}
	if !r.RangeID.Valid {
		if r.LastRange != 0 {
			return "removed"
		}
		if r.Problem != "" {
			return "failed"
		}
		return "unallocated"
	}
	switch r.RangeState {
	case "queued", "launching", "deploying", "snapshotting", "resetting":
		return "preparing"
	case "deployed":
		return "ready"
	case "failed":
		return "failed"
	case "destroying":
		return "removing"
	default:
		return "unknown"
	}
}

// cleanup is how far the removal of a seat's Range is: of every one once the Simulation is over, and before that of one
// that is being replaced.
func cleanup(r db.SimulationRosterRow) string {
	if r.State != "ended" && (!r.RangeID.Valid || r.RangeState != "destroying") {
		return ""
	}
	if r.RangeID.Valid {
		if r.RangeState != "destroying" || r.RemovalStalled {
			return "stalled"
		}
		if r.RetryAt.Valid {
			return "retrying"
		}
		return "removing"
	}
	if r.LastRange == 0 {
		return "unallocated"
	}
	switch r.Removal {
	case "range.destroyed":
		return "removed"
	case "range.found_absent":
		return "absent"
	case "range.not_ours":
		return "replaced"
	case "range.destroy_cancelled":
		return "cancelled"
	default:
		return "unknown"
	}
}

// Simulations are those l takes part in, with learn, or those l may run. With id it is that one alone, in full.
func (c *Catalog) Simulations(ctx context.Context, by identity.Login, learn bool, id int64) ([]api.Simulation, error) {
	who := db.Who(0)
	if learn {
		who = db.Who(by.ID)
	}
	args := db.SimulationRosterParams{Simulation: id, FromPerson: who.FromPerson, ToPerson: who.ToPerson}
	q := db.Or(ctx, c.pool)
	var runs Runs
	if !learn {
		var err error
		if runs, err = RunsOf(ctx, q, by, id); err != nil {
			return nil, err
		}
	}
	rows, err := q.SimulationRoster(ctx, args)
	if err != nil {
		return nil, err
	}
	if !learn {
		rows = slices.DeleteFunc(rows, func(r db.SimulationRosterRow) bool { return !runs.Has(r.ID) })
	}
	var limits api.SimulationLimits
	if !learn {
		cfg, err := q.GetSettings(ctx)
		if err != nil {
			return nil, err
		}
		if cfg.ServerBudgetOn {
			limits.Budget = cfg.ServerBudgetGb.Int32
		}
		if cfg.RangeLimitOn {
			limits.PerPerson = cfg.RangeLimit
		}
		if cfg.MaxDeploysOn {
			limits.Concurrent = cfg.MaxDeploys
		}
		if cfg.RangeLifetimeOn {
			limits.Hours = cfg.RangeLifetimeHours
		}
	}
	out := []api.Simulation{}
	review := sha256.New()
	for i, r := range rows {
		if learn && r.Cancelled {
			// A cancellation replaces the invitation, without instructions, equipment or grants.
			out = append(out, api.Simulation{ID: r.ID, Name: r.Name, StartsAt: r.StartsAt.Time, State: r.State, Cancelled: true, Seats: []api.SimulationSeat{}})
			continue
		}
		if len(out) == 0 || out[len(out)-1].ID != r.ID {
			s := api.Simulation{ID: r.ID, ScenarioID: r.ScenarioID, Name: r.Name, Description: r.Description, StartsAt: r.StartsAt.Time, State: r.State, Slug: r.Slug, Unit: r.Unit}
			s.Cancelled = r.Cancelled
			s.Minutes, s.Style = r.Minutes, r.Style
			if r.Banner {
				s.Banner = r.BlueprintID
			}
			if learn || id != 0 {
				who, err := runners(ctx, q, db.Simulation{ID: r.ID, RunBy: r.RunBy, ClassID: r.ClassID, WorkRoleID: r.WorkRoleID, InstructorID: r.InstructorID})
				if err != nil {
					return nil, err
				}
				if s.Lead = who.Lead; !learn {
					s.Runners = &who
				}
			}
			if id != 0 {
				s.Rules, s.Resources = r.Rules, r.Resources
				if learn && r.CourseID != 0 && r.State == "live" && r.Access == SeatOpen && gradedStyle(r.Style) {
					u, err := c.RangeUnit(ctx, r.CourseID, r.Unit)
					if err != nil {
						return nil, err
					}
					text, err := q.GetCourseFile(ctx, db.GetCourseFileParams{CourseID: r.CourseID, Path: u.Instructions})
					if err != nil {
						return nil, err
					}
					s.Task = exercise(u)
					s.Task.Text = string(text)
				}
			}
			if r.PreviousStart.Valid {
				s.PreviousStart = &r.PreviousStart.Time
			}
			if learn && r.State != "live" {
				s.Slug, s.Unit = "", ""
			}
			if !learn {
				s.Limits = &limits
				review.Reset()
				fmt.Fprintf(review, "%d %s %v %d %d", s.ID, s.State, limits, r.ScheduleRevision, s.StartsAt.UnixMicro())
			}
			out = append(out, s)
		}
		seat := api.SimulationSeat{PersonID: r.PersonID, Email: r.Email, Name: r.PersonName, Avatar: r.PersonAvatar, Access: r.Access, RangeID: r.RangeID.Int64, State: r.RangeState, Problem: r.Problem, Points: r.Points, Total: r.Total}
		if id != 0 {
			if r.Requested.Valid {
				seat.Help = &api.SimulationHelp{Task: r.CurrentTask, Requested: r.Requested.Time}
				if r.Acknowledged.Valid {
					seat.Help.Acknowledged = &r.Acknowledged.Time
				}
				if r.Resolved.Valid {
					seat.Help.Resolved = &r.Resolved.Time
				}
			}
			if r.ReviewedAt.Valid {
				seat.ReviewedAt = &r.ReviewedAt.Time
				seat.Feedback = r.Feedback
			}
			if r.ApprovedAt.Valid {
				seat.ApprovedAt = &r.ApprovedAt.Time
			}
		}
		if !learn {
			seat.Readiness = readiness(r)
			if r.StateSince.Valid {
				seat.StateSince = &r.StateSince.Time
			}
			seat.Cleanup = cleanup(r)
			if seat.Cleanup == "retrying" {
				seat.RetryAt = &r.RetryAt.Time
			}
			if by.IsAdmin && (r.State == "ended" || seat.Cleanup != "") {
				seat.CleanupID = r.LastRange
			}
		} else {
			// Before the start they read how far their machines are, and never which they are.
			if r.State != "ended" && r.Access == SeatOpen {
				seat.Readiness = readiness(r)
			}
			seat.PersonID, seat.Problem = 0, ""
			seat.Email, seat.Name, seat.Avatar = "", "", ""
			if r.State != "live" || r.Access != SeatOpen {
				seat.RangeID = 0
				seat.State = ""
			}
		}
		s := &out[len(out)-1]
		if !learn {
			if r.Unavailable {
				seat.Problem = "Account unavailable. Check the participant’s access."
			}
			// Ignore transient progress and scores. A replacement must invalidate even a second removal.
			fmt.Fprintf(review, "|%d %q %d %d %q %q %s", r.PersonID, r.Email, r.LastRange, seat.RangeID, seat.Readiness, seat.Problem, r.Access)
			if i+1 == len(rows) || rows[i+1].ID != s.ID {
				s.Review = fmt.Sprintf("%x", review.Sum(nil))
			}
		}
		s.Seats = append(s.Seats, seat)
	}
	if id != 0 && len(out) == 1 && out[0].Style != "" && !out[0].Cancelled && (out[0].State == "live" || out[0].State == "ended") {
		person := int64(0)
		if learn {
			person = by.ID
		}
		if err := c.evidence(ctx, &out[0], person, rows[0].CourseID, rows[0].Unit); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// The states of a seat. Whoever is suspended or removed has no way into their Range, the task, Submit or a request for help,
// and keeps every result.
const (
	SeatOpen      = "open"
	SeatSuspended = "suspended"
	SeatRemoved   = "removed"
)

// openSeats are the seats a start waits for and prepares.
func openSeats(seats []api.SimulationSeat) (out []api.SimulationSeat) {
	for _, s := range seats {
		if s.Access == SeatOpen {
			out = append(out, s)
		}
	}
	return out
}

// onRun runs f in a write transaction on Simulation id as l may run it and sees it now, which is what review names.
func (c *Catalog) onRun(ctx context.Context, ask Ask, id int64, review string, f func(ctx context.Context, q *db.Queries, l identity.Login, sim api.Simulation) error) (out api.Simulation, err error) {
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		l, err := ask(ctx)
		if err != nil || !maySchedule(l) {
			return ErrSimulation
		}
		list, err := c.Simulations(ctx, l, false, id)
		if err != nil {
			return err
		}
		if id <= 0 || len(list) != 1 || list[0].Review != review || list[0].State == "ended" {
			return ErrSimulation
		}
		if err := f(ctx, db.New(tx), l, list[0]); err != nil {
			return err
		}
		if list, err = c.Simulations(ctx, l, false, id); err != nil {
			return err
		}
		if len(list) != 1 {
			return ErrSimulation
		}
		out = list[0]
		return nil
	})
	return out, err
}

// AddParticipants gives people a seat, or opens the one of whoever was removed, and returns the Simulation as it is then.
// It starts no Range. An End that came first wins, and so does whoever else added one of them.
func (c *Catalog) AddParticipants(ctx context.Context, ask Ask, id int64, req api.AddParticipants) (api.Simulation, error) {
	return c.onRun(ctx, ask, id, req.Review, func(ctx context.Context, q *db.Queries, _ identity.Login, sim api.Simulation) error {
		people := slices.Compact(slices.Sorted(slices.Values(req.People)))
		if len(people) == 0 || len(people) != len(req.People) {
			return ErrRoster
		}
		if req.Deploy {
			if sim.State != "preparing" && sim.State != "live" {
				return ErrSimulation
			}
			sc, err := q.GetScenario(ctx, sim.ScenarioID)
			if err != nil {
				return err
			}
			if _, err := scenarioTarget(ctx, q, sc); err != nil {
				return err
			}
		}
		for _, person := range people {
			if err := c.mayJoin(ctx, q, sim, person); err != nil {
				return err
			}
			i := slices.IndexFunc(sim.Seats, func(s api.SimulationSeat) bool { return s.PersonID == person })
			if i < 0 {
				if err := q.AddSeat(ctx, db.AddSeatParams{SimulationID: id, PersonID: person}); err != nil {
					return err
				}
				continue
			}
			n, err := q.SeatAccess(ctx, db.SeatAccessParams{SimulationID: id, PersonID: person, Access: SeatOpen, Was: SeatRemoved})
			if err != nil {
				return err
			}
			if n != 1 { // here already
				return ErrRoster
			}
		}
		return nil
	})
}

// mayJoin checks that a person can take part, and that they are in the Work Role a Simulation is for.
func (c *Catalog) mayJoin(ctx context.Context, q *db.Queries, sim api.Simulation, person int64) error {
	if err := invite(ctx, q, person); err != nil || sim.Runners == nil || sim.Runners.By != runRole || sim.Runners.RoleID == 0 {
		return err
	}
	w, err := q.GetWorkRole(ctx, sim.Runners.RoleID)
	if err != nil {
		return err
	}
	in, err := inRole(ctx, q, w)
	if err == nil && !in[person] {
		err = ErrRoleRoster
	}
	return err
}

// ChangeSeat opens, suspends or removes one participant, and nothing else of theirs: their Range, results and rights outside
// this Simulation stay. With Destroy, who is removed loses their Range too, in the same step.
func (c *Catalog) ChangeSeat(ctx context.Context, ask Ask, id int64, req api.SeatChange, destroy func(ctx context.Context, q *db.Queries, by db.Person, rangeID int64) error) (before, after api.SimulationSeat, err error) {
	_, err = c.onRun(ctx, ask, id, req.Review, func(ctx context.Context, q *db.Queries, l identity.Login, sim api.Simulation) error {
		i := slices.IndexFunc(sim.Seats, func(s api.SimulationSeat) bool { return s.PersonID == req.PersonID })
		if i < 0 {
			return ErrSimulation
		}
		before = sim.Seats[i]
		if after = before; before.Access == req.Access || req.Destroy && req.Access != SeatRemoved {
			return ErrSimulation
		}
		switch req.Access {
		case SeatOpen:
			if err := c.mayJoin(ctx, q, sim, req.PersonID); err != nil {
				return err
			}
		case SeatSuspended:
			if before.Access != SeatOpen {
				return ErrSimulation
			}
		case SeatRemoved:
		default:
			return ErrSimulation
		}
		n, err := q.SeatAccess(ctx, db.SeatAccessParams{SimulationID: id, PersonID: req.PersonID, Access: req.Access, Was: before.Access})
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrSimulation
		}
		after.Access = req.Access
		if req.Destroy && before.RangeID != 0 && before.State != "destroying" {
			return destroy(ctx, q, l.Person, before.RangeID)
		}
		return nil
	})
	return before, after, err
}

type SimulationDecision struct {
	StartsAt time.Time `json:"startsAt"`
	Review   string    `json:"review"`
	PersonID int64     `json:"personId"`
	Partial  bool      `json:"partial"`
}

func (c *Catalog) SimulationAction(ctx context.Context, actor Ask, id int64, action string, req SimulationDecision, closeRanges func(context.Context, *db.Queries, db.Person, int64) error) (api.Simulation, error) {
	var out api.Simulation
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx = db.InTx(ctx, tx)
		q := db.New(tx)
		current, err := actor(ctx)
		if err != nil || !maySchedule(current) {
			return ErrSimulation
		}
		list, err := c.Simulations(ctx, current, false, id)
		if err != nil {
			return err
		}
		if len(list) != 1 || id == 0 {
			return ErrSimulation
		}
		out = list[0]
		seats := openSeats(out.Seats)
		if (action == "cancel" || action == "reschedule" || req.Review != "" || req.PersonID != 0 || req.Partial || len(out.Seats) > 1 && action != "end") && req.Review != out.Review {
			return ErrSimulation
		}
		if req.PersonID != 0 {
			if action != "deploy" || out.State == "scheduled" {
				return ErrSimulation
			}
			var found bool
			for _, seat := range seats {
				if seat.PersonID == req.PersonID && seat.RangeID == 0 && seat.Readiness != "unknown" {
					found = true
				}
			}
			if !found {
				return ErrSimulation
			}
		} else if action == "deploy" && (out.State != "scheduled" && len(out.Seats) > 1 || len(seats) == 0) {
			return ErrSimulation
		}
		if req.Partial && (action != "launch" || out.State != "preparing" || out.Unit != "") {
			return ErrSimulation
		}
		if action == "cancel" || action == "reschedule" {
			if out.State != "scheduled" && out.State != "preparing" {
				return ErrSimulation
			}
			var n int64
			if action == "cancel" {
				if !req.StartsAt.IsZero() {
					return ErrSimulation
				}
				n, err = q.CancelSimulation(ctx, id)
			} else {
				start := req.StartsAt.UTC().Truncate(time.Microsecond)
				if start.IsZero() || start.Year() < 1 || start.Year() > 9999 || start.Equal(out.StartsAt) {
					return ErrRoster
				}
				n, err = q.RescheduleSimulation(ctx, db.RescheduleSimulationParams{ID: id, StartsAt: db.At(start)})
			}
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrSimulation
			}
			if action == "cancel" {
				out.State, out.Cancelled = "ended", true
				return closeRanges(ctx, q, current.Person, id)
			}
			return nil
		}
		state := out.State
		if action == "end" {
			state = "ended"
		} else {
			if state == "ended" {
				return ErrSimulation
			}
			sc, err := q.GetScenario(ctx, out.ScenarioID)
			if err != nil {
				return err
			}
			if _, err = scenarioTarget(ctx, q, sc); err != nil {
				return err
			}
			if action == "launch" {
				switch state {
				case "scheduled":
					if len(seats) == 0 || sc.CourseID != 0 && len(seats) > 1 {
						return ErrSimulation
					}
				case "preparing":
					ready := 0
					for _, seat := range seats {
						switch seat.Readiness {
						case "ready":
							ready++
						case "failed", "removed", "unallocated":
							if !req.Partial {
								return ErrSimulation
							}
						default:
							return ErrSimulation
						}
					}
					if ready == 0 || req.Partial && ready == len(seats) {
						return ErrSimulation
					}
				default:
					return ErrSimulation
				}
				state = "live"
			} else if state == "scheduled" {
				state = "preparing"
			}
		}
		n, err := q.ChangeSimulation(ctx, db.ChangeSimulationParams{ID: id, Previous: out.State, State: state})
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrSimulation
		}
		out.State = state
		if action == "end" {
			return closeRanges(ctx, q, current.Person, id)
		}
		return nil
	})
	return out, err
}

// Seat resolves the participant and exact graded unit without impersonating a login.
func (c *Catalog) Seat(ctx context.Context, sim api.Simulation, person int64) (db.Person, db.Scenario, api.CourseUnit, error) {
	q := db.Or(ctx, c.pool)
	var unit api.CourseUnit
	p, err := q.GetPerson(ctx, person)
	if err == nil && !eligible(p) {
		err = ErrRoster
	}
	if err != nil {
		return p, db.Scenario{}, unit, err
	}
	sc, err := q.GetScenario(ctx, sim.ScenarioID)
	if err == nil && sc.CourseID != 0 {
		unit, err = c.RangeUnit(ctx, sc.CourseID, sc.Unit)
	}
	return p, sc, unit, err
}

func (c *Catalog) SeatProblem(ctx context.Context, sim, person int64, problem string) error {
	return c.pool.Write(ctx, func(q *db.Queries) error {
		return q.SeatProblem(ctx, db.SeatProblemParams{SimulationID: sim, PersonID: person, Problem: problem})
	})
}

// RecheckSeat checks in the transaction of a launch that l may still start a Range for the person, and that their seat is open.
func (c *Catalog) RecheckSeat(ctx context.Context, sim api.Simulation, person int64, l identity.Login) error {
	q := db.Or(ctx, c.pool)
	runs, err := RunsOf(ctx, q, l, sim.ID)
	if err != nil {
		return err
	}
	if !maySchedule(l) || !runs.Has(sim.ID) {
		return ErrSimulation
	}
	_, sc, _, err := c.Seat(ctx, sim, person)
	if err != nil {
		return err
	}
	if _, err = scenarioTarget(ctx, q, sc); err != nil {
		return err
	}
	return nil
}

// SimulationDirectory applies the same readiness and removal rules as an open roster.
func (c *Catalog) SimulationDirectory(ctx context.Context, by identity.Login) ([]api.SimulationRow, error) {
	q := db.Or(ctx, c.pool)
	runs, err := RunsOf(ctx, q, by, 0)
	if err != nil {
		return nil, err
	}
	rows, err := q.SimulationDirectory(ctx)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(r db.SimulationDirectoryRow) bool { return !runs.Has(r.ID) })
	var list []api.SimulationRow
	for _, r := range rows {
		if len(list) == 0 || list[len(list)-1].ID != r.ID {
			list = append(list, api.SimulationRow{Cancelled: r.Cancelled, ID: r.ID, Name: r.Name, State: r.State, StartsAt: r.StartsAt.Time, Style: r.Style, Banner: r.Banner})
		}
		run := &list[len(list)-1]
		if r.Access == SeatOpen {
			run.Participants++
		}
		seat := db.SimulationRosterRow{State: r.State, RangeID: r.RangeID, LastRange: r.LastRange, RangeState: r.RangeState, Unavailable: r.Unavailable, Problem: r.Problem, Removal: r.Removal, RemovalStalled: r.RemovalStalled, RetryAt: r.RetryAt}
		if r.State == "ended" {
			switch cleanup(seat) {
			case "removed", "absent", "unallocated", "cancelled":
			default:
				run.Issues++
			}
			continue
		}
		if r.Access != SeatOpen { // nobody waits there, but a Range that cannot be removed still takes its memory
			if cleanup(seat) == "stalled" {
				run.Issues++
			}
			continue
		}
		if r.NeedsHelp {
			if readiness(seat) == "ready" {
				run.Ready++
			}
			run.Issues++
			continue
		}
		switch readiness(seat) {
		case "ready":
			run.Ready++
		case "preparing":
		case "unallocated":
			if r.State != "scheduled" {
				run.Issues++
			}
		default:
			run.Issues++
		}
	}
	for i := range list {
		run := &list[i]
		if run.State == "ended" && run.Issues == 0 {
			continue // nobody has to do anything there
		}
		sim, err := q.GetSimulation(ctx, run.ID)
		if err != nil {
			return nil, err
		}
		who, err := runners(ctx, q, sim)
		if err != nil {
			return nil, err
		}
		if run.Lead, run.Nobody = who.Lead, len(who.People) == 0; run.Nobody {
			run.Issues++
		}
	}
	return list, nil
}
