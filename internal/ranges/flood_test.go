package ranges_test

import (
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/ranges"
)

const floodConfig = `ludus:
  - vm_name: "{{ range_id }}-box"
    hostname: "{{ range_id }}-box"
    template: %s
    vlan: 10
    ip_last_octet: 11
    ram_gb: 4
    cpus: 2
    %s: %s
`

// floodGrade grades one Check on a VM that sends without end, and returns its result, how long it took and by how much
// the heap grew at most.
func floodGrade(t *testing.T, windows bool, k api.Check, flood string) (res api.CheckResult, sent int64, took time.Duration, heap uint64) {
	t.Helper()
	config := strings.Replace(strings.Replace(strings.Replace(floodConfig, "%s", "debian-12-x64-server-template", 1), "%s", "linux", 1), "%s", "true", 1)
	if windows {
		config = strings.Replace(strings.Replace(strings.Replace(floodConfig, "%s", "win2022-server-x64-template", 1), "%s", "windows", 1), "%s", "{sysprep: false}", 1)
	}
	k.Key, k.VM, k.Points = "check", "{{ range_id }}-box", 10
	u := api.CourseUnit{Key: "one", Checks: []api.Check{k}}
	key, password := ranges.NewGraderSecrets()
	vm := fakevm.New(t)
	vm.Set(func(vm *fakevm.VM) {
		vm.Key, vm.WinPassword, vm.Flood = ranges.GraderLine(key), password, flood
	})

	// Collected often, so that what is measured is held and not garbage, on a busy machine too.
	defer debug.SetGCPercent(debug.SetGCPercent(20))
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	before, peak := m.HeapAlloc, m.HeapAlloc
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				peak = max(peak, m.HeapAlloc)
			}
		}
	}()
	began := time.Now()
	rs, err := ranges.GradeOn(config, u, key, password, vm.Dial)
	took = time.Since(began)
	close(stop)
	<-stopped
	if err != nil || len(rs) != 1 {
		t.Fatalf("grade: %v %v", rs, err)
	}
	return rs[0], vm.Sent(), took, peak - before
}

// A VM its Trainee controls may send without end: Guildhall stops reading, the Check fails with the reason, and what
// Guildhall holds of it stays small.
func TestAVMThatNeverStopsSendingIsNotReadOn(t *testing.T) {
	state := api.Check{Kind: "state", Command: "id"}
	for _, tc := range []struct {
		name, flood string
		windows     bool
		check       api.Check
		reason      string
	}{
		{"WinRM, one endless answer", "body", true, state, "more than Guildhall reads"},
		{"WinRM, a small answer that unpacks to a large one", "gzip", true, state, "could not run"},
		{"WinRM, a small answer whose XML grows when parsed", "names", true, state, "more than Guildhall reads"},
		{"SSH, stdout", "stdout", false, state, "more than Guildhall reads"},
		{"SSH, stderr", "stderr", false, state, "more than Guildhall reads"},
		{"SSH, channels", "channels", false, state, "more than Guildhall reads"},
		{"SSH, banner", "banner", false, state, "more than Guildhall reads"},
		{"SSH, a log without a line end", "line", false, api.Check{Kind: "events", Source: "auditd", Pattern: "x"}, "holds more than Guildhall reads"},
		{"SSH, a forbidden event behind a flood", "line", false, api.Check{Kind: "events", Source: "auditd", Pattern: "x", Expect: "no_match"}, "holds more than Guildhall reads"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, sent, took, heap := floodGrade(t, tc.windows, tc.check, tc.flood)
			t.Logf("sent %d MB, took %v, heap grew by %d MB", sent>>20, took, heap>>20)
			if res.Passed || !strings.Contains(res.Reason, tc.reason) {
				t.Errorf("the Check: %+v", res)
			}
			if sent > 200<<20 { // an events Check reads twice: the log, and whether it was interrupted
				t.Errorf("Guildhall read %d MB", sent>>20)
			}
			if heap > 64<<20 {
				t.Errorf("Guildhall held %d MB", heap>>20)
			}
			if took > 20*time.Second {
				t.Errorf("it took %v", took)
			}
		})
	}
}

// The most pieces of output a VM can put in one answer of the size it is asked to keep to go through; XML of a kind WinRM
// does not send does not.
func TestOnlyXMLThatWinRMSendsIsParsed(t *testing.T) {
	const envelope = `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="a" xmlns:x="x" xmlns:e="e" xmlns:n="n" xmlns:w="w" xmlns:rsp="rsp" xmlns:p="p"><s:Body><rsp:ReceiveResponse>`
	const end = `</rsp:ReceiveResponse></s:Body></s:Envelope>`
	piece := `<rsp:Stream Name="stdout" CommandId="7E1B3C52-0C2F-4C6B-9A55-3A1F0B7C9D10">eA0K</rsp:Stream>`
	if err := ranges.BoundedXML(envelope + strings.Repeat(piece, 153600/len(piece)) + end); err != nil {
		t.Error("a full answer in small pieces:", err)
	}
	if err := ranges.BoundedXML(`<?xml version="1.0" encoding="utf-8"?>` + envelope + end); err != nil {
		t.Error("an answer with an XML declaration:", err)
	}
	for name, answer := range map[string]string{
		"comments":                 envelope + strings.Repeat("x<!---->", 10) + end,
		"a processing instruction": envelope + "<?x y?>" + end,
		"a document type":          "<!DOCTYPE r>" + envelope + end,
		"another encoding":         `<?xml version="1.0" encoding="utf-16"?>` + envelope + end,
		"deep nesting":             strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100),
		"an end without a start":   "</a>",
	} {
		if ranges.BoundedXML(answer) == nil {
			t.Error("let through:", name)
		}
	}
}

// An answer that comes a byte at a time ends with its Check, not when the VM likes.
func TestAVMThatDripsItsAnswerIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	res, _, took, _ := floodGrade(t, true, api.Check{Kind: "state", Command: "id"}, "drip")
	if res.Passed || !strings.Contains(res.Reason, "did not finish within 30 seconds") || took > 35*time.Second {
		t.Fatalf("after %v: %+v", took, res)
	}
}
