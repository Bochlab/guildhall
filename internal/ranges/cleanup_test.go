package ranges_test

import (
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// A Windows Check that ran out of time leaves no shell on the VM: it takes only so many, and then no Check runs there.
func TestACheckOutOfTimeLeavesNoShell(t *testing.T) {
	t.Parallel()
	config := strings.NewReplacer("%s: %s", "windows: {sysprep: false}", "%s", "win2022-server-x64-template").Replace(floodConfig)
	u := api.CourseUnit{Key: "one", Checks: []api.Check{{Key: "check", Kind: "state", VM: "{{ range_id }}-box", Points: 10, Command: "Start-Sleep 600"}}}
	key, password := ranges.NewGraderSecrets()
	vm, hold := fakevm.New(t), make(chan struct{})
	defer close(hold)
	vm.Set(func(vm *fakevm.VM) {
		vm.Key, vm.WinPassword, vm.Hold = ranges.GraderLine(key), password, hold
	})
	rs, err := ranges.GradeOn(config, u, key, password, vm.Dial)
	if err != nil || len(rs) != 1 || !strings.Contains(rs[0].Reason, "did not finish within 30 seconds") {
		t.Fatalf("grade: %+v %v", rs, err)
	}
	if n := vm.Shells(); n != 0 {
		t.Fatalf("%d shells left on the VM", n)
	}
}
