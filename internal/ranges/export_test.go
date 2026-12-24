package ranges

import (
	"context"
	"net"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

// Secret is what the tests' Range has its grader's credentials from.
var Secret = graderSecret("a key file of thirty-two characters.")

// GraderLine is the authorized_keys line of the grader.
func GraderLine() string {
	l, err := Secret.publicKey()
	if err != nil {
		panic(err)
	}
	return l
}

// Password is the grader's on vm.
func (s graderSecret) Password(vm api.VM) string { return s.password(vm) }

// GraderPassword is the grader's password on the Windows VM named vm.
func GraderPassword(vm string) string { return Secret.password(api.VM{Name: vm}) }

// BoundedXML says whether the WinRM library may parse an answer.
func BoundedXML(answer string) error { return boundedXML(answer) }

// GradeOn grades every Check of u, as an Attempt is graded, on a Range of config that dial reaches; events Checks read
// the last hour.
func GradeOn(config string, u api.CourseUnit, dial func(ctx context.Context, network, addr string) (net.Conn, error)) ([]api.CheckResult, error) {
	vms, _, err := catalog.Network(config, nil)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	runs := runChecks(context.Background(), u, gradeTarget{rangeID: "r", number: 7, secret: Secret, dial: dial},
		window{since: db.At(now.Add(-time.Hour)), until: now}, vms, nil)
	res, _, _, _ := gradeUnit(u, nil, nil, runs, reasonNoFlag)
	return res, nil
}
