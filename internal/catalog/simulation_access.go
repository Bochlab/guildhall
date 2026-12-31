package catalog

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

// Who may run a Simulation besides the people named for it.
const (
	runNamed       = "named"
	runClass       = "class"
	runRole        = "role"
	runInstructors = "instructors"
)

// Why somebody cannot be chosen to run a Simulation.
var (
	ErrRunner     = errors.New("Choose Instructors who can sign in, and a Class or Work Role that is yours to choose.")
	ErrNoRunner   = errors.New("Choose at least one person who can run it.")
	ErrYourself   = errors.New("Nobody gives themself this right. Ask an Admin, or somebody who runs it.")
	ErrLeave      = errors.New("You could not run it any more. Name yourself, or say that you mean to leave it.")
	ErrLead       = errors.New("Whoever leads it has to be one of those who may run it.")
	ErrRoleRoster = errors.New("A Simulation of a Work Role is for the people in it. Somebody here is not.")
)

// Runs are the Simulations a login may run: see, act on and follow, and nothing outside them. Every read, action, count and
// live update of Teach asks it, and nothing else decides.
type Runs struct {
	all bool
	of  map[int64]bool
}

// Has reports whether the login may run the Simulation.
func (r Runs) Has(simulation int64) bool { return simulation > 0 && (r.all || r.of[simulation]) }

// RunsOf reads what l may run now, or with only whether that one. A login that works in one role of its person has the
// Simulations of that role alone. A write asks it in its own transaction.
func RunsOf(ctx context.Context, q *db.Queries, l identity.Login, only int64) (Runs, error) {
	r := Runs{all: l.IsAdmin, of: map[int64]bool{}}
	if l.IsAdmin || !l.IsInstructor && !l.Trainer {
		return r, nil
	}
	rows, err := q.SimulationRunners(ctx, db.SimulationRunnersParams{Simulation: only, Person: l.ID})
	if err != nil {
		return r, err
	}
	for _, x := range rows {
		if x.How == runRole && l.Trainer || x.How != runRole && l.IsInstructor {
			r.of[x.SimulationID] = true
		}
	}
	if l.Trainer && l.Everywhere { // an Admin who works as a trainer now
		runs, err := q.RoleSimulations(ctx)
		if err != nil {
			return r, err
		}
		for _, x := range runs {
			if !x.Archived {
				r.of[x.ID] = true
			}
		}
	}
	return r, nil
}

// Ask reads the login that asks. A write asks it again in its own transaction, so a right taken away since the page was
// opened decides nothing more.
type Ask func(context.Context) (identity.Login, error)

// AskOwner is Ask, with the Organizations whoever asks is an Owner of.
type AskOwner func(context.Context) (l identity.Login, owns func(organization int64) bool, err error)

// maySchedule reports whether l runs Simulations at all.
func maySchedule(l identity.Login) bool {
	return eligible(l.Person) && (l.IsAdmin || l.IsInstructor || l.Trainer)
}

func faceOf(id int64, email, name, avatar string) *api.OrgFace {
	return &api.OrgFace{ID: id, Email: email, Name: name, Avatar: avatar}
}

// runners is who may run sim now, and who leads it.
func runners(ctx context.Context, q *db.Queries, sim db.Simulation) (api.SimulationRunners, error) {
	out := api.SimulationRunners{By: sim.RunBy, ClassID: sim.ClassID.Int64, RoleID: sim.WorkRoleID.Int64, People: []api.SimulationRunner{}}
	rows, err := q.SimulationRunners(ctx, db.SimulationRunnersParams{Simulation: sim.ID})
	if err != nil {
		return out, err
	}
	for _, x := range rows {
		if n := len(out.People); n > 0 && out.People[n-1].ID == x.ID {
			out.People[n-1].How = append(out.People[n-1].How, x.How)
			continue
		}
		out.People = append(out.People, api.SimulationRunner{OrgFace: *faceOf(x.ID, x.Email, x.Name, x.Avatar), How: []string{x.How}})
	}
	if sim.InstructorID.Valid {
		p, err := q.GetPerson(ctx, sim.InstructorID.Int64)
		if err != nil {
			return out, err
		}
		face := faceOf(p.ID, p.Email, p.Name, p.Avatar)
		if p.IsAdmin && eligible(p) || hasRunner(out, p.ID) {
			out.Lead = face
		} else {
			out.Left = face
		}
	}
	if sim.ClassID.Valid {
		names, err := classNames(ctx, q)
		if err != nil {
			return out, err
		}
		out.Class = names[sim.ClassID.Int64]
	}
	if sim.WorkRoleID.Valid {
		w, err := q.GetWorkRole(ctx, sim.WorkRoleID.Int64)
		if err != nil {
			return out, err
		}
		if out.Role, out.Organization, err = roleTitle(ctx, q, w); err != nil {
			return out, err
		}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s %d %d %v", sim.RunBy, sim.ClassID.Int64, sim.WorkRoleID.Int64, sim.InstructorID)
	for _, x := range out.People {
		fmt.Fprintf(h, "|%d %v", x.ID, x.How)
	}
	out.Review = fmt.Sprintf("%x", h.Sum(nil))
	return out, nil
}

func hasRunner(x api.SimulationRunners, person int64) bool {
	return slices.ContainsFunc(x.People, func(p api.SimulationRunner) bool { return p.ID == person })
}

// roleTitle is a Work Role with its level, and its Organization.
func roleTitle(ctx context.Context, q *db.Queries, w db.WorkRole) (role, organization string, err error) {
	og, err := q.GetOrganization(ctx, w.OrganizationID)
	if err != nil || !w.LevelID.Valid {
		return w.Name, og.Name, err
	}
	levels, err := q.ListLevels(ctx)
	if i := slices.IndexFunc(levels, func(l db.ProficiencyLevel) bool { return l.ID == w.LevelID.Int64 }); i >= 0 {
		return w.Name + ", " + levels[i].Name, og.Name, err
	}
	return w.Name, og.Name, err
}

// inRole are the people who have the Work Role now.
func inRole(ctx context.Context, q *db.Queries, w db.WorkRole) (map[int64]bool, error) {
	rows, err := q.ListRolePeople(ctx, w.OrganizationID)
	in := map[int64]bool{}
	for _, x := range rows {
		if x.WorkRoleID == w.ID && x.State == "active" {
			in[x.ID] = true
		}
	}
	return in, err
}

// belongs are the people of an Organization or of any it is in.
func belongs(ctx context.Context, q *db.Queries, organization int64) (map[int64]bool, error) {
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListOrganizationPeople(ctx, 0)
	in := map[int64]bool{}
	for id := organization; id != 0; {
		for _, m := range rows {
			if m.OrganizationID == id {
				in[m.ID] = true
			}
		}
		i := slices.IndexFunc(orgs, func(o db.Organization) bool { return o.ID == id })
		if i < 0 {
			break
		}
		id = orgs[i].ParentID.Int64
	}
	return in, err
}

// pickRoles are the Work Roles in use that l may schedule a Simulation for: a trainer those they train, an Admin all, and
// an Instructor those of the Organizations they belong to.
func pickRoles(ctx context.Context, q *db.Queries, l identity.Login) ([]db.WorkRole, error) {
	roles, err := q.ListWorkRoles(ctx, 0)
	if err != nil {
		return nil, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	live := map[int64]bool{}
	for _, o := range orgs {
		live[o.ID] = !o.RetiredAt.Valid
	}
	may := map[int64]bool{}
	if l.Trainer {
		rows, err := q.TrainedRoles(ctx, l.ID)
		if err != nil {
			return nil, err
		}
		for _, w := range rows {
			may[w.ID] = true
		}
	}
	in := map[int64]bool{}
	if l.IsInstructor {
		rows, err := q.OrganizationsOf(ctx, l.ID)
		if err != nil {
			return nil, err
		}
		for _, o := range rows {
			in[o.ID] = true
		}
	}
	return slices.DeleteFunc(roles, func(w db.WorkRole) bool {
		return w.ArchivedAt.Valid || !live[w.OrganizationID] || !l.IsAdmin && !(l.Trainer && l.Everywhere) && !may[w.ID] && !in[w.OrganizationID]
	}), nil
}

// pickClasses are the Classes l may leave a Simulation to: an Admin any, and an Instructor those they teach.
func pickClasses(ctx context.Context, q *db.Queries, l identity.Login) ([]api.RoleName, error) {
	out := []api.RoleName{}
	if !l.IsAdmin && !l.IsInstructor {
		return out, nil
	}
	classes, err := q.ListClasses(ctx)
	if err != nil {
		return nil, err
	}
	teachers, err := q.ListClassInstructors(ctx)
	for _, c := range classes {
		if l.IsAdmin || slices.ContainsFunc(teachers, func(t db.ListClassInstructorsRow) bool { return t.ClassID == c.ID && t.ID == l.ID }) {
			out = append(out, api.RoleName{ID: c.ID, Name: c.Name})
		}
	}
	return out, err
}

// RunnerChoices is what l may choose from for a Simulation: the Classes, the Work Roles with the people in them, and the
// Instructors to name. Who is no Instructor or Admin reads the Instructors of their own Organizations alone: those they
// train a role of, and those they own.
func (c *Catalog) RunnerChoices(ctx context.Context, l identity.Login, owns func(int64) bool) (api.RunnerChoices, error) {
	q := db.Or(ctx, c.pool)
	out := api.RunnerChoices{Staff: l.IsAdmin || l.IsInstructor, Roles: []api.RunnerRole{}, Instructors: []api.PickPerson{}}
	var err error
	if out.Classes, err = pickClasses(ctx, q, l); err != nil {
		return out, err
	}
	roles, err := pickRoles(ctx, q, l)
	if err != nil {
		return out, err
	}
	people, err := c.Pickable(ctx)
	if err != nil {
		return out, err
	}
	known := map[int64]bool{} // the people of the Organizations whoever asks may name Instructors from
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return out, err
	}
	for _, o := range orgs {
		if owns != nil && owns(o.ID) || slices.ContainsFunc(roles, func(w db.WorkRole) bool { return w.OrganizationID == o.ID }) {
			in, err := belongs(ctx, q, o.ID)
			if err != nil {
				return out, err
			}
			for id := range in {
				known[id] = true
			}
		}
	}
	for _, w := range roles {
		in, err := inRole(ctx, q, w)
		if err != nil {
			return out, err
		}
		r := api.RunnerRole{ID: w.ID, People: []api.PickPerson{}}
		if r.Name, r.Organization, err = roleTitle(ctx, q, w); err != nil {
			return out, err
		}
		for _, p := range people {
			if in[p.ID] {
				if !out.Staff { // of the people in their role a trainer reads the name, as on its page
					p.Classes, p.Organizations = []string{}, []string{r.Organization}
				}
				r.People = append(r.People, p)
			}
		}
		out.Roles = append(out.Roles, r)
	}
	all, err := q.ListPeople(ctx)
	if err != nil {
		return out, err
	}
	for _, p := range all {
		if !eligible(p) || !p.IsAdmin && !p.IsInstructor || !out.Staff && !known[p.ID] {
			continue
		}
		out.Instructors = append(out.Instructors, api.PickPerson{ID: p.ID, Email: p.Email, Name: p.Name, Avatar: p.Avatar, Classes: []string{}, Organizations: []string{}, Staff: true})
	}
	return out, nil
}

// choose checks what l chose for a Simulation, whose people take part, and writes it. was is empty for a new
// one, which is fresh. An Owner of the Organization of its Work Role comes here without running it. In a Tx.
func choose(ctx context.Context, q *db.Queries, l identity.Login, sim db.Simulation, req api.RunnersRequest, was api.SimulationRunners, fresh bool, people []int64) (api.SimulationRunners, error) {
	runs := fresh || l.IsAdmin
	if !fresh {
		mine, err := RunsOf(ctx, q, l, sim.ID)
		if err != nil {
			return was, err
		}
		runs = mine.Has(sim.ID)
	}
	req.By = cmp.Or(req.By, runNamed)
	if req.By != runClass {
		req.ClassID = 0
	}
	if req.By != runRole {
		req.RoleID = 0
	}
	staff := l.IsAdmin || l.IsInstructor && runs
	same := !fresh && req.By == was.By && req.ClassID == was.ClassID && req.RoleID == was.RoleID
	var role db.WorkRole
	switch {
	case !same && !staff && !(fresh && req.By == runRole): // an Owner or a trainer names people for it, and it stays what it is
		return was, ErrRunner
	case !same && req.By == runClass:
		classes, err := pickClasses(ctx, q, l)
		if err != nil {
			return was, err
		}
		if !slices.ContainsFunc(classes, func(x api.RoleName) bool { return x.ID == req.ClassID }) {
			return was, ErrRunner
		}
	case !same && req.By == runRole:
		roles, err := pickRoles(ctx, q, l)
		if err != nil {
			return was, err
		}
		if !slices.ContainsFunc(roles, func(w db.WorkRole) bool { return w.ID == req.RoleID }) {
			return was, ErrRunner
		}
	case req.By != runNamed && req.By != runClass && req.By != runRole && req.By != runInstructors:
		return was, ErrRunner
	}
	if req.By == runRole {
		var err error
		if role, err = q.GetWorkRole(ctx, req.RoleID); err != nil {
			return was, db.NoRow(err, ErrRunner)
		}
	}
	if !same && req.By == runRole {
		in, err := inRole(ctx, q, role)
		if err != nil {
			return was, err
		}
		if slices.ContainsFunc(people, func(id int64) bool { return !in[id] }) {
			return was, ErrRoleRoster
		}
	}
	named := map[int64]bool{}
	for _, x := range was.People {
		if slices.Contains(x.How, runNamed) {
			named[x.ID] = true
		}
	}
	var known map[int64]bool // whom an Owner or a trainer may name
	if !staff && req.By == runRole {
		var err error
		if known, err = belongs(ctx, q, role.OrganizationID); err != nil {
			return was, err
		}
	}
	if err := q.ClearSimulationStaff(ctx, sim.ID); err != nil {
		return was, err
	}
	if fresh && req.By == runNamed {
		req.People = append(slices.Clone(req.People), l.ID)
	}
	slices.Sort(req.People)
	for _, id := range slices.Compact(req.People) {
		if !named[id] {
			p, err := q.GetPerson(ctx, id)
			if err != nil {
				return was, db.NoRow(err, ErrRunner)
			}
			if !eligible(p) || !p.IsAdmin && !p.IsInstructor || !staff && !known[id] {
				return was, ErrRunner
			}
			if id == l.ID && !runs {
				return was, ErrYourself
			}
		}
		if err := q.NameSimulationStaff(ctx, db.NameSimulationStaffParams{SimulationID: sim.ID, PersonID: id}); err != nil {
			return was, err
		}
	}
	sim.RunBy, sim.ClassID, sim.WorkRoleID = req.By, some(req.ClassID), some(req.RoleID)
	write := func() (api.SimulationRunners, error) {
		if err := q.SetSimulationRunners(ctx, db.SetSimulationRunnersParams{ID: sim.ID, RunBy: sim.RunBy, ClassID: sim.ClassID, WorkRoleID: sim.WorkRoleID, Leads: sim.InstructorID}); err != nil {
			return was, err
		}
		return runners(ctx, q, sim)
	}
	now, err := write()
	if err != nil {
		return was, err
	}
	if runs && !l.IsAdmin && !hasRunner(now, l.ID) {
		switch {
		case fresh: // an Instructor who leaves it to others keeps it by name
			if err := q.NameSimulationStaff(ctx, db.NameSimulationStaffParams{SimulationID: sim.ID, PersonID: l.ID}); err != nil {
				return was, err
			}
			if now, err = runners(ctx, q, sim); err != nil {
				return was, err
			}
		case !req.Leave:
			return was, ErrLeave
		}
	}
	if len(now.People) == 0 && !fresh {
		return was, ErrNoRunner
	}
	lead := req.LeadID
	switch {
	case lead != 0:
	case !fresh && now.Lead != nil:
		return now, nil
	case runs && (l.IsAdmin || hasRunner(now, l.ID)):
		lead = l.ID
	case len(now.People) > 0:
		lead = now.People[0].ID
	}
	if sim.InstructorID = some(lead); !sim.InstructorID.Valid {
		return now, nil
	}
	if !hasRunner(now, lead) {
		p, err := q.GetPerson(ctx, lead)
		if err != nil {
			return was, db.NoRow(err, ErrLead)
		}
		if !p.IsAdmin || !eligible(p) || p.ID != l.ID { // an Admin leads what they take themself
			return was, ErrLead
		}
	}
	return write()
}

// Unled counts the Simulations that have not ended and that nobody but an Admin may run any more.
func (c *Catalog) Unled(ctx context.Context) (n int, err error) {
	q := db.Or(ctx, c.pool)
	open, err := q.OpenSimulations(ctx)
	if err != nil {
		return 0, err
	}
	rows, err := q.SimulationRunners(ctx, db.SimulationRunnersParams{})
	led := map[int64]bool{}
	for _, x := range rows {
		led[x.SimulationID] = true
	}
	for _, id := range open {
		if !led[id] {
			n++
		}
	}
	return n, err
}

func some(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: id != 0} }

// SetRunners chooses who may run a Simulation, as somebody who may run it or an Owner of its Work Role, and returns who
// could before and can now. A Simulation that ended has them too, for its cleanup and feedback.
func (c *Catalog) SetRunners(ctx context.Context, ask AskOwner, id int64, req api.RunnersRequest) (was, now api.SimulationRunners, err error) {
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		q := db.New(tx)
		l, owns, err := ask(ctx)
		if err != nil {
			return ErrSimulation
		}
		sim, err := q.GetSimulation(ctx, id)
		if err != nil {
			return db.NoRow(err, ErrSimulation)
		}
		runs, err := RunsOf(ctx, q, l, id)
		if err != nil {
			return err
		}
		owner := false
		if sim.RunBy == runRole && sim.WorkRoleID.Valid {
			w, err := q.GetWorkRole(ctx, sim.WorkRoleID.Int64)
			if err != nil {
				return err
			}
			owner = owns(w.OrganizationID)
		}
		if !runs.Has(id) && !owner {
			return ErrSimulation
		}
		if was, err = runners(ctx, q, sim); err != nil {
			return err
		}
		if req.Review != was.Review {
			return ErrSimulation
		}
		seats, err := q.SimulationPeople(ctx, id)
		if err != nil {
			return err
		}
		now, err = choose(ctx, q, l, sim, req, was, false, seats)
		return err
	})
	return was, now, err
}

// RoleRuns are the Simulations of the Work Roles of the Organizations that owns says, for their Owners: who may run each,
// and nothing of who takes part.
func (c *Catalog) RoleRuns(ctx context.Context, l identity.Login, owns func(int64) bool) ([]api.RoleRun, error) {
	q := db.Or(ctx, c.pool)
	rows, err := q.RoleSimulations(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := RunsOf(ctx, q, l, 0)
	if err != nil {
		return nil, err
	}
	out, over := []api.RoleRun{}, map[int64]int{}
	for _, x := range rows {
		if !owns(x.OrganizationID) && !runs.Has(x.ID) {
			continue
		}
		if x.State == "ended" {
			if over[x.WorkRoleID]++; over[x.WorkRoleID] > 5 { // the newest are enough here
				continue
			}
		}
		sim, err := q.GetSimulation(ctx, x.ID)
		if err != nil {
			return nil, err
		}
		who, err := runners(ctx, q, sim)
		if err != nil {
			return nil, err
		}
		out = append(out, api.RoleRun{ID: x.ID, Name: x.Name, State: x.State, Cancelled: x.Cancelled, StartsAt: x.StartsAt.Time, RoleID: x.WorkRoleID, Runners: &who, Runs: runs.Has(x.ID)})
	}
	return out, nil
}
