package ranges

import (
	"context"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	people "github.com/Bochlab/guildhall/internal/identity"
)

// SimulationProgress uses saved milestones for the entire roster. Refreshing Teach
// never calls Ludus per participant or discloses the source log. list is what whoever asks may run (catalog.RunsOf).
func (r *Ranges) SimulationProgress(ctx context.Context, list []api.Simulation) error {
	only := int64(0)
	if len(list) == 1 {
		only = list[0].ID
	}
	rows, err := db.Or(ctx, r.pool).SimulationSteps(ctx, only)
	if err != nil {
		return err
	}
	byID := make(map[int64]*api.Progress, len(rows))
	for _, x := range rows {
		byID[x.ID] = progress(db.Range{State: x.State, Steps: x.Steps, Step: x.Step, CreateAttemptedAt: x.CreateAttemptedAt}, 0)
	}
	for _, s := range list {
		for i, seat := range s.Seats {
			s.Seats[i].Progress = byID[seat.RangeID]
		}
	}
	return nil
}

// seat is the deployed Range of one participant, for whoever may run the Simulation now.
func (r *Ranges) seat(ctx context.Context, l people.Login, sim, id int64) (db.Range, error) {
	q := db.Or(ctx, r.pool)
	runs, err := catalog.RunsOf(ctx, q, l, sim)
	if err != nil {
		return db.Range{}, err
	}
	if !runs.Has(sim) {
		return db.Range{}, ErrNotFound
	}
	row, err := q.InspectSeat(ctx, db.InspectSeatParams{Simulation: sim, RangeID: id})
	return row, db.NoRow(err, ErrNotFound)
}

// MayInspect is nil while l may run the Simulation and the Range is the deployed one of a seat of it. It asks the database
// alone, so it may be asked often.
func (r *Ranges) MayInspect(ctx context.Context, l people.Login, sim, id int64) error {
	_, err := r.seat(ctx, l, sim, id)
	return err
}

// Seat returns the ways to the Workstation of one participant, for whoever may run the Simulation. Their logs and power
// controls stay with normal access.
func (r *Ranges) Seat(ctx context.Context, l people.Login, sim, id int64) (Seat, error) {
	row, err := r.seat(ctx, l, sim, id)
	if err != nil {
		return Seat{}, err
	}
	t, err := r.targetOf(ctx, row)
	return Seat{r, t}, err
}

// SimulationVMs is what the machines of one participant are and do, for whoever may run the Simulation.
func (r *Ranges) SimulationVMs(ctx context.Context, l people.Login, sim, id int64) ([]api.VM, error) {
	at, err := r.Seat(ctx, l, sim, id)
	if err != nil {
		return nil, err
	}
	t := at.t
	lr, err := r.reach(ctx, t)
	if err != nil {
		return nil, err
	}
	net, err := topologyOf(t, lr.VMs)
	if err != nil {
		return nil, err
	}
	// The design can predict an address. Only report one observed by Ludus.
	for i := range net.VMs {
		net.VMs[i].IP = ""
	}
	for _, actual := range lr.VMs {
		found := false
		for i, vm := range net.VMs {
			if vm.Name == actual.Name || vm.Router && actual.IsRouter {
				net.VMs[i].Reported = true
				net.VMs[i].Name = actual.Name
				net.VMs[i].IP = actual.IP
				found = true
				break
			}
		}
		if !found {
			net.VMs = append(net.VMs, api.VM{Name: actual.Name, IP: actual.IP, Router: actual.IsRouter, RAMGB: float64(actual.RAM), Reported: true, PoweredOn: actual.PoweredOn})
		}
	}
	return net.VMs, nil
}

// EndSimulation runs in the transaction closing the grant. Either every remaining
// Range has durable work or the instructor sees an error. No provider I/O here.
func (r *Ranges) EndSimulation(ctx context.Context, q *db.Queries, by db.Person, sim int64, correlation string, keep func(int64, DestroyRequest) error) error {
	rows, err := q.SimulationEquipment(ctx, sim)
	if err != nil {
		return err
	}
	var ids []int64
	for _, x := range rows {
		if x.State == "destroying" {
			continue
		}
		if err := r.startRemoval(ctx, q, by, db.Range{ID: x.ID, PersonID: x.PersonID, Number: x.Number, State: x.State, LudusRangeID: x.LudusRangeID}, correlation, keep); err != nil {
			return err
		}
		ids = append(ids, x.ID)
	}
	return r.jobs.Add(ctx, q, jobDestroy, ids...)
}

func (r *Ranges) startRemoval(ctx context.Context, q *db.Queries, by db.Person, row db.Range, correlation string, keep func(int64, DestroyRequest) error) error {
	d := removalRequest(by, row)
	if err := q.StartDestroy(ctx, db.StartDestroyParams{ID: row.ID, Reason: d.Reason, Correlation: correlation}); err != nil {
		return err
	}
	return keep(row.ID, d)
}

// How somebody has the Range of one seat removed: a failed one cleared, a removal that stopped tried again by an Admin, or
// any other destroyed while the Simulation goes on.
const (
	ClearSeat   = "clear"
	RetrySeat   = "retry"
	DestroySeat = "destroy"
)

// DestroySeatIn starts the removal of the Range a seat has now, in the transaction of q that decided it.
func (r *Ranges) DestroySeatIn(ctx context.Context, q *db.Queries, by db.Person, sim, id int64, correlation string, keep func(int64, DestroyRequest) error) error {
	row, err := q.RemovableSeat(ctx, db.RemovableSeatParams{Simulation: sim, Equipment: id, How: DestroySeat})
	if err != nil {
		return db.NoRow(err, catalog.ErrSimulation)
	}
	if err := r.startRemoval(ctx, q, by, row, correlation, keep); err != nil {
		return err
	}
	return r.jobs.Add(ctx, q, jobDestroy, id)
}

// RemoveSeat has the Range of one seat removed. id is that exact Range: a request made for the one before it takes nothing.
// Verify the binding and role in the write transaction. The worker checks the
// provider identity again before deletion. Never reset an active retry schedule.
func (r *Ranges) RemoveSeat(ctx context.Context, how string, actor catalog.Ask, sim, id int64, correlation string, keep func(context.Context, *db.Queries, DestroyRequest) error) error {
	return r.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx = db.InTx(ctx, tx)
		q := db.New(tx)
		current, err := actor(ctx)
		if err != nil {
			return err
		}
		runs, err := catalog.RunsOf(ctx, q, current, sim)
		if err != nil {
			return err
		}
		if !runs.Has(sim) || how == RetrySeat && !current.IsAdmin {
			return catalog.ErrSimulation
		}
		row, err := q.RemovableSeat(ctx, db.RemovableSeatParams{Simulation: sim, Equipment: id, How: how})
		if err != nil {
			return db.NoRow(err, catalog.ErrSimulation)
		}
		d := removalRequest(current.Person, row)
		// An older End might have been interrupted before it could enqueue the first job.
		if err := q.StartDestroy(ctx, db.StartDestroyParams{ID: id, Reason: d.Reason, Correlation: correlation}); err != nil {
			return err
		}
		if err := r.jobs.Add(ctx, q, jobDestroy, id); err != nil {
			return err
		}
		return keep(ctx, q, d)
	})
}
