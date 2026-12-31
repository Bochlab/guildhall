package ranges

import (
	"context"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

func simulationOwner(p db.Person) int64 {
	if p.IsAdmin {
		return 0
	}
	return p.ID
}

// SimulationProgress uses saved milestones for the entire roster. Refreshing Teach
// never calls Ludus per participant or discloses the source log.
func (r *Ranges) SimulationProgress(ctx context.Context, p db.Person, list []api.Simulation) error {
	args := db.SimulationStepsParams{Instructor: simulationOwner(p)}
	if len(list) == 1 {
		args.Simulation = list[0].ID
	}
	rows, err := db.Or(ctx, r.pool).SimulationSteps(ctx, args)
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

// SimulationVMs permits inspection of this instructor's deployed seat only.
// Normal access to consoles, credentials, logs and power controls is unchanged.
func (r *Ranges) SimulationVMs(ctx context.Context, p db.Person, sim, id int64) ([]api.VM, error) {
	if !p.IsAdmin && !p.IsInstructor {
		return nil, ErrNotFound
	}
	row, err := db.Or(ctx, r.pool).InspectSeat(ctx, db.InspectSeatParams{Simulation: sim, RangeID: id, Instructor: simulationOwner(p)})
	if err != nil {
		return nil, db.NoRow(err, ErrNotFound)
	}
	t, err := r.targetOf(ctx, row)
	if err != nil {
		return nil, err
	}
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
		d := removalRequest(by, db.Range{PersonID: x.PersonID, Number: x.Number, State: x.State, LudusRangeID: x.LudusRangeID})
		if err := q.StartDestroy(ctx, db.StartDestroyParams{ID: x.ID, Reason: d.Reason, Correlation: correlation}); err != nil {
			return err
		}
		if err := keep(x.ID, d); err != nil {
			return err
		}
		ids = append(ids, x.ID)
	}
	return r.jobs.Add(ctx, q, jobDestroy, ids...)
}

// RemoveSeat clears one failed deployment or revives one stopped cleanup job.
// Verify the binding and role in the write transaction. The worker checks the
// provider identity again before deletion. Never reset an active retry schedule.
func (r *Ranges) RemoveSeat(ctx context.Context, retry bool, actor func(context.Context) (db.Person, error), sim, id int64, correlation string, keep func(context.Context, *db.Queries, DestroyRequest) error) error {
	return r.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx = db.InTx(ctx, tx)
		q := db.New(tx)
		current, err := actor(ctx)
		if err != nil {
			return err
		}
		if current.Disabled || current.Deleting || !current.IsAdmin && (retry || !current.IsInstructor) {
			return catalog.ErrSimulation
		}
		row, err := q.RemovableSeat(ctx, db.RemovableSeatParams{Simulation: sim, Equipment: id, Instructor: simulationOwner(current), Retry: retry})
		if err != nil {
			return db.NoRow(err, catalog.ErrSimulation)
		}
		d := removalRequest(current, row)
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
