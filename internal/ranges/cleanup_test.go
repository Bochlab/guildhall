package ranges_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// Every Windows VM has a grader's password of its own, but the controllers of one domain, which have one account there.
func TestOnlyTheControllersOfADomainShareTheGradersPassword(t *testing.T) {
	config := "ludus:\n"
	for i, domain := range []string{"{fqdn: guild.test, role: primary-dc}", "{fqdn: GUILD.test, role: alt-dc}", "{fqdn: guild.test, role: member}", "{fqdn: east.guild.test, role: primary-dc}"} {
		config += fmt.Sprintf("  - {vm_name: \"{{ range_id }}-%d\", template: win2022-server-x64-template, domain: %s}\n", i, domain)
	}
	vms, _, err := catalog.Network(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := []string{}
	for _, vm := range vms[1:] { // after the router
		p = append(p, ranges.Secret.Password(vm))
	}
	if p[0] != p[1] || p[2] == p[0] || p[3] == p[0] || p[3] == p[2] {
		t.Fatalf("the passwords: %q", p)
	}
}

// A Windows Check that ran out of time leaves no shell on the VM: it takes only so many, and then no Check runs there.
func TestACheckOutOfTimeLeavesNoShell(t *testing.T) {
	t.Parallel()
	config := strings.NewReplacer("%s: %s", "windows: {sysprep: false}", "%s", "win2022-server-x64-template").Replace(floodConfig)
	u := api.CourseUnit{Key: "one", Checks: []api.Check{{Key: "check", Kind: "state", VM: "{{ range_id }}-box", Points: 10, Command: "Start-Sleep 600"}}}
	vm, hold := fakevm.New(t), make(chan struct{})
	defer close(hold)
	vm.Set(func(vm *fakevm.VM) {
		vm.Key, vm.WinPasswords, vm.Hold = ranges.GraderLine(), map[string]string{"10.11": ranges.GraderPassword(u.Checks[0].VM)}, hold
	})
	rs, err := ranges.GradeOn(config, u, vm.Dial)
	if err != nil || len(rs) != 1 || !strings.Contains(rs[0].Reason, "did not finish within 30 seconds") {
		t.Fatalf("grade: %+v %v", rs, err)
	}
	if n := vm.Shells(); n != 0 {
		t.Fatalf("%d shells left on the VM", n)
	}
}
