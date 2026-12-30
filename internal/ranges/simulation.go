package ranges

import (
	"context"

	"github.com/Bochlab/guildhall/internal/api"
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
	rows, err := db.Or(ctx, r.pool).SimulationSteps(ctx, simulationOwner(p))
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
