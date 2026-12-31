package catalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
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
	err := c.pool.Write(ctx, func(q *db.Queries) error {
		if _, err := scenarioTarget(ctx, q, db.Scenario{BlueprintID: x.BlueprintID, CourseID: x.CourseID, Unit: x.Unit}); err != nil {
			return err
		}
		if x.Previous != 0 {
			if _, err := q.GetScenario(ctx, x.Previous); err != nil {
				return db.NoRow(err, ErrScenario)
			}
		}
		args := db.CreateScenarioParams{Name: x.Name, Description: x.Description, BlueprintID: x.BlueprintID, CourseID: x.CourseID, Unit: x.Unit, Previous: x.Previous, Minutes: x.Minutes, Rules: x.Rules, Resources: x.Resources}
		if x.CourseID != 0 {
			co, err := q.GetCourse(ctx, x.CourseID)
			if err != nil {
				return err
			}
			u, err := FindUnit(co.Units, x.Unit)
			if err != nil {
				return err
			}
			notes, err := q.GuideNotes(ctx, x.CourseID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			b, err := json.Marshal(api.InstructorGuide{Revision: notes.Revision, Notes: notes.Notes, Items: guideItems(co.Slug, []api.CourseUnit{u})})
			if err != nil {
				return err
			}
			args.Guide = string(b)
		}
		var err error
		id, err = q.CreateScenario(ctx, args)
		return err
	})
	return id, err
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

func (c *Catalog) Schedule(ctx context.Context, by int64, x api.Simulation, people []int64) (int64, error) {
	if len(people) == 0 || x.StartsAt.IsZero() {
		return 0, ErrRoster
	}
	var id int64
	err := c.pool.Write(ctx, func(q *db.Queries) error {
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
		id, err = q.ScheduleSimulation(ctx, db.ScheduleSimulationParams{ScenarioID: sc.ID, InstructorID: sql.NullInt64{Int64: by, Valid: true}, Name: x.Name, Description: x.Description, StartsAt: db.At(x.StartsAt.UTC())})
		if err != nil {
			return err
		}
		seen := map[int64]bool{}
		for _, person := range people {
			if seen[person] {
				continue
			}
			seen[person] = true
			p, err := q.GetPerson(ctx, person)
			if err != nil {
				return db.NoRow(err, ErrRoster)
			}
			if !eligible(p) {
				return ErrRoster
			}
			if err = q.AddSeat(ctx, db.AddSeatParams{SimulationID: id, PersonID: person}); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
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

func cleanup(r db.SimulationRosterRow) string {
	if r.State != "ended" {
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

func (c *Catalog) Simulations(ctx context.Context, by db.Person, learn bool, id int64) ([]api.Simulation, error) {
	who := db.Who(0)
	if learn {
		who = db.Who(by.ID)
	}
	args := db.SimulationRosterParams{Simulation: id, FromPerson: who.FromPerson, ToPerson: who.ToPerson}
	if !learn && !by.IsAdmin {
		args.Instructor = by.ID
	}
	rows, err := db.Or(ctx, c.pool).SimulationRoster(ctx, args)
	if err != nil {
		return nil, err
	}
	var limits api.SimulationLimits
	if !learn {
		cfg, err := db.Or(ctx, c.pool).GetSettings(ctx)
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
			if id != 0 {
				s.Instructor, s.Minutes, s.Rules, s.Resources, s.Style = r.InstructorEmail, r.Minutes, r.Rules, r.Resources, r.Style
				if learn && r.CourseID != 0 && r.State == "live" && gradedStyle(r.Style) {
					q := db.Or(ctx, c.pool)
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
		seat := api.SimulationSeat{PersonID: r.PersonID, Email: r.Email, RangeID: r.RangeID.Int64, State: r.RangeState, Problem: r.Problem, Points: r.Points, Total: r.Total}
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
			if by.IsAdmin && r.State == "ended" {
				seat.CleanupID = r.LastRange
			}
		} else {
			seat.PersonID, seat.Problem = 0, ""
			seat.Email = ""
			if r.State != "live" {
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
			fmt.Fprintf(review, "|%d %q %d %d %q %q", r.PersonID, r.Email, r.LastRange, seat.RangeID, seat.Readiness, seat.Problem)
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

type SimulationDecision struct {
	StartsAt time.Time `json:"startsAt"`
	Review   string    `json:"review"`
	PersonID int64     `json:"personId"`
	Partial  bool      `json:"partial"`
}

func (c *Catalog) SimulationAction(ctx context.Context, actor func(context.Context) (db.Person, error), id int64, action string, req SimulationDecision, closeRanges func(context.Context, *db.Queries, db.Person, int64) error) (api.Simulation, error) {
	var out api.Simulation
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx = db.InTx(ctx, tx)
		q := db.New(tx)
		current, err := actor(ctx)
		if err != nil || !eligible(current) || (!current.IsAdmin && !current.IsInstructor) {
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
		if (action == "cancel" || action == "reschedule" || req.Review != "" || req.PersonID != 0 || req.Partial || len(out.Seats) > 1 && action != "end") && req.Review != out.Review {
			return ErrSimulation
		}
		if req.PersonID != 0 {
			if action != "deploy" || out.State == "scheduled" {
				return ErrSimulation
			}
			var found bool
			for _, seat := range out.Seats {
				if seat.PersonID == req.PersonID && seat.RangeID == 0 && seat.Readiness != "unknown" {
					found = true
				}
			}
			if !found {
				return ErrSimulation
			}
		} else if action == "deploy" && out.State != "scheduled" && len(out.Seats) > 1 {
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
				return closeRanges(ctx, q, current, id)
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
					if sc.CourseID != 0 && len(out.Seats) > 1 {
						return ErrSimulation
					}
				case "preparing":
					ready := 0
					for _, seat := range out.Seats {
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
					if ready == 0 || req.Partial && ready == len(out.Seats) {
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
			return closeRanges(ctx, q, current, id)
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

func (c *Catalog) RecheckSeat(ctx context.Context, sim api.Simulation, person int64, by db.Person) error {
	q := db.Or(ctx, c.pool)
	instructor, err := q.GetPerson(ctx, by.ID)
	if err != nil || !eligible(instructor) || (!instructor.IsInstructor && !instructor.IsAdmin) {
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
func (c *Catalog) SimulationDirectory(ctx context.Context, by db.Person) ([]api.SimulationRow, error) {
	instructor := by.ID
	if by.IsAdmin {
		instructor = 0
	}
	rows, err := db.Or(ctx, c.pool).SimulationDirectory(ctx, instructor)
	if err != nil {
		return nil, err
	}
	var list []api.SimulationRow
	for _, r := range rows {
		if len(list) == 0 || list[len(list)-1].ID != r.ID {
			list = append(list, api.SimulationRow{Cancelled: r.Cancelled, ID: r.ID, Name: r.Name, State: r.State, StartsAt: r.StartsAt.Time})
		}
		run := &list[len(list)-1]
		run.Participants++
		seat := db.SimulationRosterRow{State: r.State, RangeID: r.RangeID, LastRange: r.LastRange, RangeState: r.RangeState, Unavailable: r.Unavailable, Problem: r.Problem, Removal: r.Removal, RemovalStalled: r.RemovalStalled, RetryAt: r.RetryAt}
		if r.State == "ended" {
			switch cleanup(seat) {
			case "removed", "absent", "unallocated", "cancelled":
			default:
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
	return list, nil
}
