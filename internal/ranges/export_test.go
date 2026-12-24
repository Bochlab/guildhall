package ranges

import (
	"context"
	"net"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

// GraderLine is the authorized_keys line of a grader key.
func GraderLine(key string) string {
	l, err := graderPublicKey(key)
	if err != nil {
		panic(err)
	}
	return l
}

// NewGraderSecrets is what a launch gives the grader of a Range.
func NewGraderSecrets() (key, password string) { return newGraderSecrets() }

// BoundedXML says whether the WinRM library may parse an answer.
func BoundedXML(answer string) error { return boundedXML(answer) }

// GradeOn grades every Check of u, as an Attempt is graded, on a Range of config that dial reaches; events Checks read
// the last hour.
func GradeOn(config string, u api.CourseUnit, key, password string, dial func(ctx context.Context, network, addr string) (net.Conn, error)) ([]api.CheckResult, error) {
	vms, _, err := catalog.Network(config, nil)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	runs := runChecks(context.Background(), u, gradeTarget{rangeID: "r", number: 7, key: key, password: password, dial: dial},
		window{since: db.At(now.Add(-time.Hour)), until: now}, vms, nil)
	res, _, _, _ := gradeUnit(u, nil, nil, runs, reasonNoFlag)
	return res, nil
}
