package ranges

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

// step is a part of a launch as people read it. They read says and nothing else: a deploy log holds flags and logins, so
// no word of it goes to them.
type step struct {
	key, says string
	// plays are the parts of Ludus's deploy that it covers, by the names its log gives them (range-management/ludus.yml at
	// 2.3.11). A play under no step, as a newer Ludus may have, changes nothing.
	plays []string
}

// The steps in the order Ludus takes them. The first and the last are Guildhall's own.
var steps = []step{
	{"create", "Creating the Range", nil},
	{"network", "Setting up the network", []string{"Pre run checks", "Deploy the router VM", "Configure the router", "Setup VLANs", "Apply all user defined network rules to the router"}},
	{"vms", "Making the VMs", []string{"Deploy DC VMs", "Deploy non-DC VMs"}},
	{"start", "Waiting for the VMs to start", []string{"Collect VM names", "Ensure all VMs have an IP address", "Ensure all VM control interfaces are available"}},
	{"names", "Giving the VMs their names and addresses", []string{"Configure IP and Hostname for all VMs", "Add all hosts to DNS on the router"}},
	{"sysprep", "Preparing Windows", []string{"Collect Windows VMs to sysprep", "Sysprep Windows VMs"}},
	{"domain", "Setting up the domain", []string{"Collect DC VM names", "Configure primary DC", "Configure additional DCs"}},
	{"windows", "Setting up Windows", []string{"Collect Non-DC Windows VM names", "Configure Windows VMs", "Install additional tools on Windows VMs"}},
	{"join", "Joining the VMs to the domain", []string{"Collect Windows VMs to join to the domain", "Domain join Windows VMs"}},
	{"software", "Installing software", []string{"Collect Windows VMs to install Office on", "Install Office", "Install Visual Studio", "Install Linux packages"}},
	{"lab", "Setting up the lab on the VMs", []string{"Collect VMs with user-defined roles", "Add user-defined roles to VMs", "Run user-defined roles"}},
	{"snapshot", "Saving how it starts, for Reset", nil},
}

// stepsOf lists the steps a launch of a range config takes: Ludus names every play in its log, also those with nothing to
// do. roles: Guildhall adds its own. reset: the snapshot that Reset goes back to is taken.
func stepsOf(config string, roles, reset bool) (db.Strings, error) {
	vms, _, err := catalog.Network(config, nil)
	if err != nil {
		return nil, err
	}
	has := map[string]bool{"create": true, "network": true, "vms": true, "start": true, "names": true, "lab": roles, "snapshot": reset}
	for _, vm := range vms {
		has["domain"] = has["domain"] || vm.Controls != ""
		has["windows"] = has["windows"] || vm.Windows && vm.Controls == ""
		has["join"] = has["join"] || vm.Windows && vm.DomainRole == "member"
	}
	var parts struct {
		Ludus []struct {
			Windows any   `yaml:"windows"`
			Linux   any   `yaml:"linux"`
			Roles   []any `yaml:"roles"`
		} `yaml:"ludus"`
	}
	if err := yaml.Unmarshal([]byte(config), &parts); err != nil {
		return nil, err
	}
	for _, vm := range parts.Ludus {
		win, _ := vm.Windows.(map[string]any) // may be a bare true
		linux, _ := vm.Linux.(map[string]any)
		has["sysprep"] = has["sysprep"] || win["sysprep"] == true
		has["software"] = has["software"] || win["office_version"] != nil || win["visual_studio_version"] != nil || linux["packages"] != nil
		has["lab"] = has["lab"] || len(vm.Roles) > 0
	}
	out := db.Strings{}
	for _, s := range steps {
		if has[s.key] {
			out = append(out, s.key)
		}
	}
	return out, nil
}

// progress is how far a Range's launch is, in Guildhall's words; nil when it is not on its way and did not fail.
func progress(x db.Range, usual int64) *api.Progress {
	at := int(x.Step)
	switch x.State {
	case "launching":
		at = 0
	case "deploying":
		at = max(at, 1) // it is Ludus's from here, whatever its log says yet
	case "snapshotting":
		at = len(x.Steps) - 1
	case "failed":
	default:
		return nil
	}
	if at < 0 || at >= len(x.Steps) {
		return nil
	}
	i := slices.IndexFunc(steps, func(s step) bool { return s.key == x.Steps[at] })
	if i < 0 {
		return nil
	}
	out := &api.Progress{Step: at + 1, Steps: len(x.Steps), Says: steps[i].says, UsualSeconds: int(usual)}
	if x.CreateAttemptedAt.Valid {
		out.Began = &x.CreateAttemptedAt.Time
	}
	return out
}

var (
	// headLine is a play or a task of an Ansible log.
	headLine = regexp.MustCompile(`^(PLAY|TASK|RUNNING HANDLER) \[(.*?)\]`)
	// failLine is a host's failure: "fatal: [DC01]: FAILED! => {...}", or "failed: [DC01] (item=x) => {...}".
	failLine = regexp.MustCompile(`^(?:fatal|failed): \[([^\]]+)\](.*?) ?=> ?(.*)$`)
	// recapLine counts what became of a host; one that failed and was rescued has failed=0.
	recapLine = regexp.MustCompile(`^(\S+)\s+: ok=\d+\s.*\bunreachable=(\d+)\s+failed=(\d+)`)
)

// stepOf is the index in all of the step a play belongs to, or -1.
func stepOf(all []string, play string) int {
	i := slices.IndexFunc(steps, func(s step) bool { return slices.Contains(s.plays, play) })
	if i < 0 {
		return -1
	}
	return slices.Index(all, steps[i].key)
}

// lastStep is the furthest of the steps all that a part of a deploy log names, or -1.
func lastStep(all []string, log string) int {
	at := -1
	for line := range strings.Lines(log) {
		if m := headLine.FindStringSubmatch(line); m != nil && m[1] == "PLAY" {
			at = max(at, stepOf(all, m[2]))
		}
	}
	return at
}

// whyFailed reads in a whole deploy log at which of the steps all it failed, -1 when it does not say, and why. The why
// is of the log's own words, so only whoever may read the log may read it (server.readsLog).
func whyFailed(all []string, log string) (at int, why string) {
	type failure struct {
		host, task, text string
		at               int
	}
	var failures []failure
	var task, last string
	at = -1
	down := map[string]bool{} // the hosts the recap counts as failed
	for line := range strings.Lines(log) {
		line = strings.TrimRight(line, "\r\n")
		if m := headLine.FindStringSubmatch(line); m != nil {
			if task = m[2]; m[1] == "PLAY" {
				at, task = max(at, stepOf(all, m[2])), ""
			}
		} else if m := failLine.FindStringSubmatch(line); m != nil {
			failures = append(failures, failure{m[1], task, failText(m[3]), at})
		} else if strings.TrimSpace(line) == "...ignoring" && len(failures) > 0 {
			failures = failures[:len(failures)-1]
		} else if m := recapLine.FindStringSubmatch(line); m != nil {
			down[m[1]] = m[2] != "0" || m[3] != "0"
		} else if m := strings.TrimLeft(line, "["); strings.HasPrefix(m, "ERROR") {
			last = strings.TrimLeft(strings.TrimPrefix(m, "ERROR"), "]:! ")
		}
	}
	// A host is out after the failure that nothing rescued, its last one. What went wrong first is the cause: a domain
	// controller that failed takes those down that join its domain.
	cause := -1
	for i, f := range failures {
		if len(down) > 0 && !down[f.host] || slices.ContainsFunc(failures[i+1:], func(g failure) bool { return g.host == f.host }) {
			continue
		}
		cause = i
		break
	}
	if cause < 0 {
		return at, brief(last)
	}
	f := failures[cause]
	where := f.host
	if f.task != "" {
		where += fmt.Sprintf(", at \"%s\"", brief(f.task))
	}
	return f.at, where + ": " + f.text
}

// failText is the useful line of what a module answered: its message, and the last line of its errors when the message
// says nothing by itself.
func failText(answer string) string {
	var out map[string]any
	if json.Unmarshal([]byte(answer), &out) != nil {
		return brief(answer)
	}
	msg := ""
	for _, k := range []string{"msg", "message", "censored", "reason"} {
		if v, ok := out[k]; ok && msg == "" {
			msg = fmt.Sprint(v)
		}
	}
	if low := strings.ToLower(msg); msg == "" || strings.HasPrefix(low, "non-zero return code") || strings.HasPrefix(low, "module failure") {
		for _, k := range []string{"stderr", "module_stderr", "stdout", "module_stdout"} {
			if s, _ := out[k].(string); strings.TrimSpace(s) != "" {
				lines := strings.Split(strings.TrimSpace(s), "\n")
				return brief(strings.TrimSpace(msg + " " + lines[len(lines)-1]))
			}
		}
	}
	if msg == "" {
		return "it gave no reason"
	}
	return brief(msg)
}

// brief is s on one line, cut where nobody reads on.
func brief(s string) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > 300 {
		return string(r[:297]) + "..."
	}
	return string(r)
}

// follow notes the step a running deploy is at, from what its log says since the last look. Ludus's answer is a help, no
// more: without one the step stays.
func (r *Ranges) follow(ctx context.Context, row db.Range, userID string) {
	from := 0
	if v, ok := r.read.Load(row.ID); ok {
		from = v.(int)
	}
	text, next, err := r.ludus.Logs(ctx, userID, row.LudusRangeID, from)
	if err != nil {
		return
	}
	// The last line may be half written: it is read again. A cursor that went back is a log begun anew.
	if next = max(next-1, 0); next < from-1 {
		next = 0
	}
	r.read.Store(row.ID, next)
	at := lastStep(row.Steps, text)
	if at <= int(row.Step) {
		return
	}
	if err := r.pool.Write(ctx, func(q *db.Queries) error {
		return q.SetRangeStep(ctx, db.SetRangeStepParams{ID: row.ID, Step: int32(at)})
	}); err != nil {
		r.log.Warn("could not note how far a launch is", "range", row.ID, "err", err)
	}
}

// broke marks a Range failed whose deploy Ludus ended with state: at which step for everyone, and why for staff.
func (r *Ranges) broke(ctx context.Context, row db.Range, userID, state string) (outcome, error) {
	r.read.Delete(row.ID)
	row.Step = max(row.Step, 1) // Ludus had it
	why := ""
	if text, _, err := r.ludus.Logs(ctx, userID, row.LudusRangeID, 0); err != nil {
		r.log.Warn("could not read why a deploy failed", "range", row.ID, "err", err)
	} else {
		var at int
		if at, why = whyFailed(row.Steps, text); at > 0 {
			row.Step = int32(at)
		}
	}
	msg := "The launch failed"
	if state == "ABORTED" { // by hand: what failed before that is not why
		msg, why = "The launch was stopped", ""
	}
	row.State = "failed"
	if p := progress(row, 0); p != nil {
		msg += fmt.Sprintf(" at step %d of %d: %s", p.Step, p.Steps, p.Says)
	}
	msg += ". Ludus reported " + state + "."
	row.State = "deploying"
	return r.move(ctx, row, "failed", msg, done, func(q *db.Queries) error {
		if err := q.SetRangeWhy(ctx, db.SetRangeWhyParams{ID: row.ID, Step: row.Step, Why: why}); err != nil {
			return err
		}
		return r.endTest(ctx, q, row.ID, msg) // every Author reads that one, so no word of the log
	})
}

// Why is what the deploy log says of why a Range failed, in the log's words: only for whoever may read that log.
func (r *Ranges) Why(ctx context.Context, id int64) (string, error) {
	row, err := db.Or(ctx, r.pool).GetRange(ctx, id)
	return row.Why, db.NoRow(err, ErrNotFound)
}

// keptTimes is how many launches of a Range design its usual time comes from: enough for one slow launch not to count, few
// enough to follow a design that changed.
const keptTimes = 9

// took counts how long a launch that just ended well was on its way, from its first call to Ludus: the wait in the Launch
// Queue is no part of it.
func (r *Ranges) took(ctx context.Context, q *db.Queries, row db.Range) error {
	r.read.Delete(row.ID)
	if !row.CreateAttemptedAt.Valid {
		return nil
	}
	b, err := q.GetBlueprint(ctx, row.BlueprintID)
	if err != nil {
		return err
	}
	kept, err := q.GetLaunchTimes(ctx, b.Slug)
	if err = db.NoRow(err, nil); err != nil {
		return err
	}
	secs := int64(math.Ceil(time.Since(row.CreateAttemptedAt.Time).Seconds()))
	kept = append(kept, max(secs, 1))
	kept = kept[max(0, len(kept)-keptTimes):]
	sorted := slices.Sorted(slices.Values(kept))
	return q.SetLaunchTimes(ctx, db.SetLaunchTimesParams{Slug: b.Slug, LaunchTimes: kept, LaunchUsual: sorted[len(sorted)/2]})
}
