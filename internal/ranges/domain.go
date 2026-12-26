package ranges

import (
	"context"
	"errors"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

// ErrDomainUnavailable refuses a Submit without revealing a VM's response.
var ErrDomainUnavailable = errors.New("Guildhall could not confirm the workstation's domain connection. No Submit was used. Wait for the workstation to finish starting, then try again. If this continues, tell your Instructor before resetting the Range.")

// A member can accept WinRM while its domain is still coming up. Win32_ComputerSystem
// roles 1 and 3 are member workstation and member server. Never test a controller.
const memberProbe = `$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$pc = Get-CimInstance -ClassName Win32_ComputerSystem
if (-not $pc.PartOfDomain -or $pc.DomainRole -notin 1,3) { exit 1 }
if ((Test-ComputerSecureChannel) -ne $true) { exit 1 }
$pc.Domain`

// requireDomain runs only the fixed read above, never author code. Check both the
// held VM and the release before contacting it. Submit rechecks the binding in its
// transaction. The readiness observation itself earns no credit.
func (r *Ranges) requireDomain(ctx context.Context, rg db.Range, u Unit, courseID int64) error {
	q := db.Or(ctx, r.pool)
	bp, err := q.GetBlueprint(ctx, rg.BlueprintID)
	if err != nil {
		return err
	}
	if err := provisioned(ctx, q, rg.PersonID, rg, bp, courseID, u.Key, false); err != nil {
		return err
	}
	config, err := rangeConfig(bp, rg.Workstation)
	if err != nil {
		return err
	}
	vms, _, err := catalog.Network(config, nil)
	if err != nil {
		return err
	}
	tg := r.gradeTarget(rg)
	vm, _, ip, reason, _ := checkVM(api.Check{VM: u.RequireDomain}, tg, vms, nil)
	if reason != "" || !vm.Windows || vm.DomainRole != "member" || vm.Domain == "" {
		return RangeMismatchError{"this Range lacks the Windows domain member the unit needs"}
	}
	if !r.answers(ctx) {
		return ErrNoTunnel
	}
	ctx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()
	ready := false
	fault := safely(ctx, func() {
		exit, out, stderr, err := tg.runWinRM(ctx, vm, ip, memberProbe)
		ready = err == nil && exit == 0 && strings.TrimSpace(stderr) == "" && strings.EqualFold(strings.TrimSpace(out), vm.Domain)
	})
	if fault != nil || !ready {
		return ErrDomainUnavailable
	}
	return nil
}
