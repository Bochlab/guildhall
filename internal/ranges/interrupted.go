package ranges

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// Why an events Check that must not match failed on a VM whose logging may have been interrupted.
const (
	reasonInterrupted = "The logging was interrupted on the VM %s, so Guildhall cannot tell that this did not happen."
	reasonNoTraces    = "Guildhall could not read whether the logging on the VM %s was interrupted."
)

// logTraces is what interrupted the logging on one VM in the window, each "<VM>: <what>", or why Guildhall could not
// tell (reason, also set when something was).
type logTraces struct {
	found  []string
	reason string
	err    error // what kept Guildhall from telling, as in stateRun
}

// interruptions reads, on the VM vmKey names, the traces that stopping, reconfiguring, or clearing
// the logging leaves in the window events Checks read. sources are the log sources the VM's events Checks read. A
// VM the Checks cannot reach or have no window for gives nothing: they fail with that reason already.
func (tg gradeTarget) interruptions(ctx context.Context, vmKey string, sources []string, w window, vms []api.VM, live []ludus.VM) logTraces {
	vm, name, ip, reason, _ := checkVM(api.Check{VM: vmKey}, tg, vms, live)
	if _, failed := w.failed[vmKey]; reason != "" || !w.since.Valid || failed {
		return logTraces{}
	}
	ctx, cancel := context.WithTimeout(ctx, eventsTimeout)
	defer cancel()
	var errOut capped
	var exit int
	var err error
	var read interface {
		line(string)
		result() (found []string, complete bool)
	}
	lines := &lineWriter{}
	if vm.Windows {
		if w.marks[vmKey] == nil {
			return logTraces{}
		}
		var ends map[string]int64 // nil: no end
		if w.ends != nil {
			if ends = w.ends[vmKey]; ends == nil {
				return logTraces{}
			}
		}
		read = &winTraceRead{marks: w.marks[vmKey], sysmon: slices.Contains(sources, "sysmon"), seen: map[string]bool{}}
		lines.fn = read.line
		exit, err = tg.streamWinRM(ctx, vm, ip, winTracesCommand(w.marks[vmKey], ends), eventsTimeout, lines, &errOut)
	} else {
		mark := "#guildhall-" + strings.ToLower(rand.Text()[:10])
		audit := slices.Contains(sources, "auditd")
		read = &linuxTraceRead{mark: mark, audit: audit, done: map[string]bool{}}
		lines.fn = read.line
		exit, err = tg.streamSSH(ctx, ip, tracesCommand(mark, audit, w.since.Time, w.until), lines, &errOut)
	}
	lines.flush()
	found, complete := read.result()
	// A trace found is an interruption however the read ended; finding none counts only from a read that is
	// whole: every section there, each command ended well, nothing cut off.
	if len(found) == 0 && (err != nil || exit != 0 || lines.full || !complete) {
		return logTraces{reason: fmt.Sprintf(reasonNoTraces, name), err: err}
	}
	if len(found) == 0 {
		return logTraces{}
	}
	for i := range found {
		found[i] = name + ": " + found[i]
	}
	return logTraces{found: found, reason: fmt.Sprintf(reasonInterrupted, name)}
}

// tracesCommand is the query for interrupted logging on a Linux VM, in sections each opened by "<mark> <name>"
// and closed by "<mark> rc <exit code>", so a failed command is never lost behind the next: whether the journal
// holds an entry from before the window, what it says of the auditd unit in the window, and with auditd, whether
// the audit log holds a record from before the window and its records of auditd stopping or its rules changing
// (added or removed) in the window. The window ends at until, the Submit, when it is not zero. No pipe: its exit
// code would be the last command's. mark is random, so no logged text can pass for it.
func tracesCommand(mark string, audit bool, since, until time.Time) string {
	s := since.Unix()
	section := func(name, cmd string) string {
		return fmt.Sprintf("; echo \"$m %s\"; %s 2>&1; echo \"$m rc $?\"", name, cmd)
	}
	unit, traces := fmt.Sprintf("sudo journalctl --no-pager -q -o cat -u auditd.service --since @%d", s),
		"sudo TZ=UTC LC_ALL=C ausearch --input-logs --raw -m DAEMON_END,CONFIG_CHANGE -ts "+auditTimeArg(since)
	if !until.IsZero() {
		unit += fmt.Sprintf(" --until @%d", untilSecond(until).Unix())
		traces += " -te " + auditTimeArg(untilSecond(until))
	}
	q := "m='" + mark + "'" +
		section("journal", fmt.Sprintf("sudo journalctl --no-pager -q -o short-unix -n 1 --until @%d", s)) +
		section("unit", unit)
	if audit {
		q += section("audit", "sudo TZ=UTC LC_ALL=C ausearch --input-logs --raw --just-one -te "+auditTimeArg(since)) +
			section("traces", traces)
	}
	return q
}

// auditStamp is the time of a raw audit record, in Unix seconds.
var auditStamp = regexp.MustCompile(`msg=audit\((\d+)`)

// linuxTraceRead reads tracesCommand's answer line by line: what interrupted the logging since the window began.
type linuxTraceRead struct {
	mark    string
	audit   bool
	section string
	seen    bool // the section printed an entry or record
	none    bool // ausearch said "<no matches>"
	said    bool // the section printed anything
	done    map[string]bool
	found   []string
}

func (t *linuxTraceRead) add(s string) {
	if !slices.Contains(t.found, s) {
		t.found = append(t.found, s)
	}
}

func (t *linuxTraceRead) line(l string) {
	l = strings.TrimSpace(l)
	if rest, ok := strings.CutPrefix(l, t.mark+" "); ok {
		if rc, ok := strings.CutPrefix(rest, "rc "); ok {
			// ausearch exits 1 when nothing matched: with --raw it prints nothing (Debian 13, audit 4.0.2), else
			// "<no matches>". An error it prints, such as a log it cannot open, keeps the section unread.
			if rc == "0" || (rc == "1" && (t.none || !t.said) && (t.section == "audit" || t.section == "traces")) {
				t.done[t.section] = true
				switch {
				case t.section == "journal" && !t.seen:
					t.add("the journal no longer reaches back to the start of the window")
				case t.section == "audit" && !t.seen:
					t.add("the audit log no longer reaches back to the start of the window")
				}
			}
			t.section = ""
			return
		}
		t.section, t.seen, t.none, t.said = rest, false, false, false
		return
	}
	if l == "" {
		return
	}
	t.said = true
	if l == "<no matches>" {
		t.none = true
		return
	}
	switch t.section {
	case "journal": // "<unix seconds>.<micro> host program: message", from before the window
		f, _, _ := strings.Cut(l, " ")
		if _, err := strconv.ParseFloat(f, 64); err == nil {
			t.seen = true
		}
	case "unit":
		switch {
		case strings.Contains(l, "code=killed"), strings.Contains(l, "code=dumped"):
			t.add("auditd was killed")
		case strings.HasPrefix(l, "Stopping auditd"), strings.HasPrefix(l, "Stopped auditd"), strings.Contains(l, "The audit daemon is exiting"):
			t.add("auditd was stopped")
		}
	case "audit": // a record from before the window
		if auditStamp.MatchString(l) {
			t.seen = true
		}
	case "traces":
		switch {
		case strings.HasPrefix(l, "type=DAEMON_END "):
			t.add("auditd was stopped")
		case !strings.HasPrefix(l, "type=CONFIG_CHANGE "):
		case strings.Contains(l, " op=remove_rule "):
			t.add("audit rules were removed")
		case strings.Contains(l, " op=add_rule "):
			// Any rule added in the window, by any account: a "never" rule silences what the Checks read.
			// Guildhall's own rules load at deploy, before the window, and a boot after Reset loads them before
			// auditd writes its log, so neither is here.
			t.add("audit rules were added")
		case strings.Contains(l, " audit_enabled=0 "):
			t.add("auditing was switched off")
		}
	}
}

// result: complete when every section the query asked for ended well.
func (t *linuxTraceRead) result() ([]string, bool) {
	complete := t.done["journal"] && t.done["unit"] && (!t.audit || (t.done["audit"] && t.done["traces"]))
	return t.found, complete
}

// winTraceIDs are the events that record the logging being interrupted, by log: the Security log cleared (1102)
// or the audit policy changed (4719), another log cleared (System 104), Sysmon's config changed (16).
// System 7036 for Sysmon stopping is asked for apart, by service name, as every service writes it.
var winTraceIDs = map[string]string{"Security": "EventID=1102 or EventID=4719", "System": "EventID=104", "Microsoft-Windows-Sysmon/Operational": "EventID=16"}

// winTracesCommand is the query for interrupted logging on a Windows VM whose logs stood at marks at deploy, and
// at ends at the Submit (nil: no end): for each marked log, a line "#<tab>log<tab>oldest<tab>newest" record ID (or "gone" for a log that is no longer
// there), then each trace event after the mark and up to the end, "log<tab>event ID<tab>message", and last
// "#<tab>end".
func winTracesCommand(marks, ends map[string]int64) string {
	var q []string
	for _, l := range markedLogs {
		end := int64(-1)
		if ends != nil {
			end = ends[l]
		}
		q = append(q, fmt.Sprintf("@('%s',%d,%d,'%s')", l, marks[l], end, winTraceIDs[l]))
	}
	return strings.ReplaceAll(`[Console]::OutputEncoding=[Text.Encoding]::UTF8
function T($l,$x){try{Get-WinEvent -LogName $l -FilterXPath $x -Oldest -EA Stop|%{$m=$_.Message;if(!$m){$m=($_.Properties|%{$_.Value}) -join ' '};"$l^t$($_.Id)^t"+($m -replace '\s+',' ')}}catch{if($_.FullyQualifiedErrorId -notlike 'NoMatchingEventsFound*'){[Console]::Error.WriteLine($_);exit 1}}}
foreach($e in @(`+strings.Join(q, ",")+`)){$l,$n,$u,$f=$e;$r="EventRecordID>$n";if($u -ge 0){$r+=" and EventRecordID<=$u"}
if(!(Get-WinEvent -ListLog $l -EA SilentlyContinue)){"#^t$l^tgone";continue}
$o=$w='';try{$o=(Get-WinEvent -LogName $l -MaxEvents 1 -Oldest -EA Stop).RecordId;$w=(Get-WinEvent -LogName $l -MaxEvents 1 -EA Stop).RecordId}catch{}
"#^t$l^t$o^t$w"
if($f){T $l "*[System[$r and ($f)]]"}
if($l -eq 'System'){T $l "*[System[$r and EventID=7036]] and *[EventData[Data[@Name='param1']='Sysmon64']]"}}
"#^tend"`, "^", "`")
}

// winCleared is the log a System 104 event says was cleared.
var winCleared = regexp.MustCompile(`The (\S+) log file was cleared`)

// winTraceRead reads winTracesCommand's answer line by line: what interrupted the logging after marks. sysmon: an
// events Check on the VM reads Sysmon, whose log is then gone only when Sysmon was uninstalled.
type winTraceRead struct {
	marks  map[string]int64
	sysmon bool
	seen   map[string]bool // the logs the answer told of, and "end"
	found  []string
}

func (t *winTraceRead) add(s string) {
	if !slices.Contains(t.found, s) {
		t.found = append(t.found, s)
	}
}

func winShort(log string) string {
	for s, l := range winLogs {
		if l == log {
			return map[string]string{"sysmon": "Sysmon", "security": "Security", "powershell": "PowerShell"}[s]
		}
	}
	return log
}

func (t *winTraceRead) line(l string) {
	f := strings.Split(strings.TrimRight(l, "\r\n"), "\t")
	if f[0] == "#" && len(f) == 2 && f[1] == "end" {
		t.seen["end"] = true
		return
	}
	if f[0] == "#" && len(f) == 3 && f[2] == "gone" {
		t.seen[f[1]] = true
		if f[1] == winLogs["sysmon"] && t.sysmon {
			t.add("the Sysmon log is gone: Sysmon was uninstalled")
		}
		return
	}
	if f[0] == "#" && len(f) == 4 {
		t.seen[f[1]] = true
		mark := t.marks[f[1]]
		oldest, _ := strconv.ParseInt(f[2], 10, 64)
		newest, err := strconv.ParseInt(f[3], 10, 64)
		switch {
		case mark == 0: // empty or not there at deploy
		case err != nil || newest < mark:
			t.add("the " + winShort(f[1]) + " log was cleared")
		case oldest > mark+1:
			t.add("the " + winShort(f[1]) + " log no longer reaches back to the start of the window")
		}
		return
	}
	if len(f) < 3 {
		return
	}
	switch f[0] + " " + f[1] {
	case "Security 1102":
		t.add("the Security log was cleared")
	case "Security 4719":
		t.add("the audit policy was changed")
	case "Microsoft-Windows-Sysmon/Operational 16":
		t.add("Sysmon's configuration was changed")
	case "System 7036":
		if strings.Contains(f[2], "stopped") {
			t.add("Sysmon was stopped")
		}
	case "System 104":
		if m := winCleared.FindStringSubmatch(f[2]); m != nil && slices.Contains(markedLogs, m[1]) {
			t.add("the " + winShort(m[1]) + " log was cleared")
		}
	}
}

// result: complete when the answer told of every marked log and reached its end.
func (t *winTraceRead) result() ([]string, bool) {
	complete := t.seen["end"]
	for _, l := range markedLogs {
		complete = complete && t.seen[l]
	}
	// A clear keeps the record numbers going, so a cleared log also starts after its mark: say only that it was cleared.
	found := slices.DeleteFunc(t.found, func(s string) bool {
		log, ok := strings.CutSuffix(s, " log no longer reaches back to the start of the window")
		return ok && slices.Contains(t.found, log+" log was cleared")
	})
	return found, complete
}

// lineWriter hands each line written to it to fn as the answer streams in, reading at most maxLogRead bytes, and
// maxEntry of one line (full: it stopped there). flush hands on the last line once the answer is read; a line cut by the cap is dropped.
type lineWriter struct {
	fn   func(string)
	line []byte
	read int
	full bool
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	if w.full {
		return n, nil
	}
	if w.read+len(p) > maxLogRead {
		p, w.full = p[:maxLogRead-w.read], true
	}
	w.read += len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if len(w.line)+max(i, 0) > maxEntry {
			w.full = true
			break
		}
		if i < 0 {
			w.line = append(w.line, p...)
			break
		}
		w.line = append(w.line, p[:i]...)
		w.fn(string(w.line))
		w.line, p = w.line[:0], p[i+1:]
	}
	return n, nil
}

func (w *lineWriter) flush() {
	if len(w.line) > 0 && !w.full {
		w.fn(string(w.line))
	}
	w.line = nil
}
