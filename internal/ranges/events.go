package ranges

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
)

const (
	eventsTimeout = 90 * time.Second // per events query
	maxLogRead    = 64 << 20         // what one events query reads of a log
	maxShown      = 3                // matching events staff are shown
	maxShownEvent = 500              // bytes of each
)

// Why an events Check failed without being decided.
const (
	reasonNoWindow = "This Range has no start for the window its logs are read in: its Range Unit had no events Check when it was launched. Destroy it and launch the Range Unit again."
	reasonLogSlow  = "Reading the %s log on the VM %s did not finish within 90 seconds."
	reasonNoLog    = "Guildhall could not read the %s log on the VM %s."
	reasonLogBig   = "The %s log on the VM %s holds more than Guildhall reads at one Submit (64 MB, 1 MB in one event) since the window began, and what it read did not decide this Check."
	reasonNoMarks  = "Guildhall could not read where the logs on the VM %s stood when the Range was deployed, so its events Checks cannot be graded. Destroy the Range and launch the Range Unit again: %v"
	reasonVMMarks  = "Guildhall could not read where the logs on the VM %s stood when the Range was deployed, so this Check cannot be graded. Destroy the Range and launch the Range Unit again."
	reasonNoEnds   = "Guildhall could not read where the logs on the VM %s stood at Submit, so this Check cannot be graded. Submit again: %s"
)

// winLogs are the Windows event logs an events Check reads, by source.
var winLogs = map[string]string{"sysmon": "Microsoft-Windows-Sysmon/Operational", "security": "Security", "powershell": "Microsoft-Windows-PowerShell/Operational"}

// markedLogs are the logs whose newest record is kept at deploy on each Windows VM an events Check names: those
// the sources read, and System, which records another log being cleared or Sysmon stopping.
var markedLogs = []string{"Security", "System", "Microsoft-Windows-Sysmon/Operational", "Microsoft-Windows-PowerShell/Operational"}

// window is what an Attempt's events Checks read, fixed at its Submit: from since on Linux, or after
// each Windows log's mark at deploy, to until on Linux (zero: no end), or each Windows log's end at Submit (ends nil:
// no end), by the VM's name in the Course file. failed says why a VM's ends could not be read at Submit.
type window struct {
	since  db.Time
	until  time.Time
	marks  map[string]map[string]int64
	ends   map[string]map[string]int64
	failed map[string]string
}

// logEnds is how an Attempt keeps where each Windows log stood at its Submit.
type logEnds struct {
	Marks  map[string]map[string]int64 `json:"marks"`
	Failed map[string]string           `json:"failed,omitempty"`
}

// attemptWindow is the window at's events Checks read: its own, or for a test run, which is no
// Attempt, the Range's as it is now, with no end.
func attemptWindow(at db.Attempt, rg db.Range) window {
	if !at.LogsUntil.Valid {
		w := window{since: rg.LogsSince}
		json.Unmarshal(rg.LogMarks, &w.marks)
		return w
	}
	w := window{since: at.LogsSince, until: at.LogsUntil.Time}
	json.Unmarshal(at.LogMarks, &w.marks)
	var e logEnds
	json.Unmarshal(at.LogEnds, &e)
	w.ends, w.failed = e.Marks, e.Failed
	if w.ends == nil {
		w.ends = map[string]map[string]int64{}
	}
	return w
}

// marksCommand prints each marked log's newest event record ID: 0 for a log that is empty or not there, and for
// any other error it says why and exits 1, so a log that could not be read never passes for an empty one.
var marksCommand = func() string {
	q := make([]string, len(markedLogs))
	for i, l := range markedLogs {
		q[i] = "'" + l + "'"
	}
	return strings.Join(q, ",") + "|%{$r=0;try{$r=(Get-WinEvent -LogName $_ -MaxEvents 1 -EA Stop).RecordId}catch{if($_.FullyQualifiedErrorId -notlike 'NoMatching*'){[Console]::Error.WriteLine($_);exit 1}};\"$_`t$r\"}"
}()

// winEventsCommand is the query an events Check runs on a Windows VM: the grader's SID and DOMAIN\name, then every event of log
// after record after and up to record end (-1: no end), of event ID id when it is not 0, oldest first, one line each: record ID, time in UTC, event
// ID, the accounts it names (UserId, SubjectUserSid, TargetUserSid, User, SubjectUserName, TargetUserName), and the
// message on one line. The pattern
// never goes to the VM, where the query is itself logged. It stays well under the 8 KB WinRM allows.
func winEventsCommand(log string, id int, after, end int64) string {
	filter := fmt.Sprintf("EventRecordID>%d", after)
	if end >= 0 {
		filter += fmt.Sprintf(" and EventRecordID<=%d", end)
	}
	if id != 0 {
		filter += fmt.Sprintf(" and EventID=%d", id)
	}
	// The script is written with ^ for PowerShell's escape character, a backquote, which a Go raw string cannot hold.
	return strings.ReplaceAll(`[Console]::OutputEncoding=[Text.Encoding]::UTF8
$i=[Security.Principal.WindowsIdentity]::GetCurrent();"$($i.User.Value)^t$($i.Name)"
try{Get-WinEvent -LogName '`+log+`' -FilterXPath '*[System[`+filter+`]]' -Oldest -EA Stop|%{
$d=@{};([xml]$_.ToXml()).Event.EventData.Data|%{if($_.Name){$d[$_.Name]=$_.'#text'}}
$m=$_.Message;if(!$m){$m=$d.Values -join ' '}
"{0}^t{1:o}^t{2}^t{3},{4},{5},{6},{7},{8}^t{9}" -f $_.RecordId,$_.TimeCreated.ToUniversalTime(),$_.Id,$_.UserId,$d.SubjectUserSid,$d.TargetUserSid,$d.User,$d.SubjectUserName,$d.TargetUserName,($m -replace '\s+',' ')
}}catch{if($_.FullyQualifiedErrorId -like 'NoMatchingEventsFound*'){exit 0};[Console]::Error.WriteLine($_);exit 1}`, "^", "`")
}

// logMarks reads the newest record of each Windows log on every Windows VM an events Check of row names, by the
// VM's name in the Course file. failed holds why, for each VM it could not read, also by its name in the Course
// file; the VMs that answered keep their marks.
func (r *Ranges) logMarks(ctx context.Context, q *db.Queries, row db.Range) (marks map[string]map[string]int64, failed map[string]vmFailure, err error) {
	checks, err := q.ListRangeChecks(ctx, row.ID)
	if err != nil {
		return nil, nil, err
	}
	var keys []string
	for _, k := range checks {
		if winLogs[k.Source] != "" && !slices.Contains(keys, k.Vm) {
			keys = append(keys, k.Vm)
		}
	}
	if len(keys) == 0 {
		return map[string]map[string]int64{}, nil, nil
	}
	b, err := q.GetBlueprint(ctx, row.BlueprintID)
	if err != nil {
		return nil, nil, err
	}
	vms, _, err := catalog.Network(b.RangeConfig, nil)
	if err != nil {
		return nil, nil, err
	}
	marks, failed = r.gradeTarget(row).readMarks(ctx, vms, keys)
	return marks, failed, nil
}

// maxVMReads is how many VMs Guildhall reads at once for one Range.
const maxVMReads = 4

// noVM is a Check naming a VM the Range does not have: waiting does not change it.
type noVM string

func (e noVM) Error() string { return string(e) }

// vmFailure is why a VM, by its name in the Range, could not be read.
type vmFailure struct {
	name string
	err  error
}

// readMarks reads the newest record of each marked log on each of the Windows VMs keys names, at most maxVMReads
// at once, each on its own: marks, and why each VM that did not answer, by the VM's name in the Course file.
func (tg gradeTarget) readMarks(ctx context.Context, vms []api.VM, keys []string) (marks map[string]map[string]int64, failed map[string]vmFailure) {
	marks, failed = map[string]map[string]int64{}, map[string]vmFailure{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, maxVMReads)
	for _, key := range keys {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			name := key
			var m map[string]int64
			var err error
			if bad := safely(ctx, func() { name, m, err = tg.readMark(ctx, vms, key) }); bad != nil {
				err = bad
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed[key] = vmFailure{name, err}
			} else {
				marks[key] = m
			}
		})
	}
	wg.Wait()
	return marks, failed
}

// readMark reads the newest record of each marked log on the VM key names.
func (tg gradeTarget) readMark(ctx context.Context, vms []api.VM, key string) (name string, marks map[string]int64, err error) {
	vm, name, ip, reason, _ := checkVM(api.Check{VM: key}, tg, vms, nil)
	if reason != "" {
		return key, nil, noVM(reason)
	}
	ctx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()
	exit, out, errOut, err := tg.runWinRM(ctx, vm, ip, marksCommand)
	if err == nil && exit != 0 {
		err = fmt.Errorf("exit %d: %s", exit, strings.TrimSpace(errOut))
	}
	if err != nil {
		return name, nil, err
	}
	marks = map[string]int64{}
	for l := range strings.Lines(out) {
		log, n, _ := strings.Cut(strings.TrimSpace(l), "\t")
		if v, err := strconv.ParseInt(n, 10, 64); err == nil && slices.Contains(markedLogs, log) {
			marks[log] = v
		}
	}
	if len(marks) != len(markedLogs) {
		return name, nil, fmt.Errorf("unexpected answer: %s", clip(out))
	}
	return name, marks, nil
}

// sessionsCommand prints logind's entries of the grader's sessions from since on, then "#": an events query starts
// with it to know the processes that led them, which log the grader's SSH login before it has a login uid.
func sessionsCommand(since time.Time) string {
	return fmt.Sprintf("{ sudo journalctl --no-pager -q -o json --output-fields=LEADER,SESSION_ID,USER_ID,_UID,_SYSTEMD_UNIT _SYSTEMD_UNIT=systemd-logind.service USER_ID=%s --since @%d 2>/dev/null; echo '#'; }", graderUser, since.Unix())
}

// eventsCommand is the query an events Check runs on a Linux VM: every event of its source from since on, after
// what leaves out the grader's own: its sessions, and for the journal its uid first; up to until, the Submit,
// when it is not zero. The pattern never goes to the VM, where the query is itself logged.
func eventsCommand(source string, since, until time.Time) string {
	if source == "auditd" {
		// Without a terminal ausearch reads standard input unless given --input-logs. -ts takes the date in the
		// locale's %x format and the local zone, so both are fixed; ausearch is in /sbin, which sudo's PATH holds.
		q := fmt.Sprintf("%s && sudo TZ=UTC LC_ALL=C ausearch --input-logs -i -ts %s", sessionsCommand(since), auditTimeArg(since))
		if !until.IsZero() {
			q += " -te " + auditTimeArg(untilSecond(until))
		}
		return q
	}
	q := fmt.Sprintf("id -u && %s && sudo journalctl --no-pager -q -o json --output-fields=MESSAGE,_COMM,_PID,_UID,_AUDIT_LOGINUID,_SYSTEMD_UNIT,USER_ID,UNIT --since @%d", sessionsCommand(since), since.Unix())
	if !until.IsZero() {
		q += fmt.Sprintf(" --until @%d", untilSecond(until).Unix())
	}
	return q
}

// untilSecond is the end of the second t falls in: the tools take whole seconds, and an event logged in the second
// of the Submit, before it, counts.
func untilSecond(t time.Time) time.Time { return t.Truncate(time.Second).Add(time.Second) }

// auditTimeArg is t as ausearch's -ts and -te take it: the date and time in the C locale's format, in UTC.
func auditTimeArg(t time.Time) string {
	return fmt.Sprintf("$(TZ=UTC LC_ALL=C date -d @%d '+%%x %%T')", t.Unix())
}

// events reads one log on one VM as the grader account, over the Attempt's window w, from the post-deploy snapshot
// or the last Reset to the Submit, once for every events Check in ks, which all name that VM, source, and event ID, and matches each Check's
// pattern against each event it read, by Check key.
func (tg gradeTarget) events(ctx context.Context, ks []api.Check, w window, vms []api.VM, live []ludus.VM) map[string]stateRun {
	k := ks[0]
	out := map[string]stateRun{}
	all := func(run stateRun) map[string]stateRun {
		for _, k := range ks {
			if _, ok := out[k.Key]; !ok {
				out[k.Key] = run
			}
		}
		return out
	}
	vm, name, ip, reason, off := checkVM(k, tg, vms, live)
	switch {
	case reason != "":
		return all(stateRun{Reason: reason})
	case vm.Windows != (winLogs[k.Source] != ""):
		return all(stateRun{Reason: fmt.Sprintf(reasonNoRun, name)})
	case !w.since.Valid:
		return all(stateRun{Reason: reasonNoWindow})
	}
	var after, end int64 = 0, -1
	if vm.Windows {
		var ok bool
		if after, ok = w.marks[k.VM][winLogs[k.Source]]; !ok {
			if len(w.marks) > 0 { // other VMs' marks were read: this one did not answer at deploy
				return all(stateRun{Reason: fmt.Sprintf(reasonVMMarks, name)})
			}
			return all(stateRun{Reason: reasonNoWindow})
		}
		if why, ok := w.failed[k.VM]; ok {
			return all(stateRun{Reason: fmt.Sprintf(reasonNoEnds, name, why)})
		}
		if w.ends != nil {
			if end, ok = w.ends[k.VM][winLogs[k.Source]]; !ok {
				return all(stateRun{Reason: fmt.Sprintf(reasonNoEnds, name, "no answer kept")})
			}
		}
	}
	m := &matcher{source: k.Source}
	for _, k := range ks {
		re, err := regexp.Compile(k.Pattern)
		if err != nil {
			out[k.Key] = stateRun{Reason: fmt.Sprintf(reasonNoRun, name), Found: clip("error: " + err.Error())}
			continue
		}
		m.pats = append(m.pats, &pattern{key: k.Key, re: re})
	}
	if len(m.pats) == 0 {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, eventsTimeout)
	defer cancel()
	var errOut capped
	var exit int
	var err error
	if vm.Windows {
		exit, err = tg.streamWinRM(ctx, vm, ip, winEventsCommand(winLogs[k.Source], k.EventID, after, end), eventsTimeout, m, &errOut)
	} else {
		exit, err = tg.streamSSH(ctx, ip, eventsCommand(k.Source, w.since.Time, w.until), m, &errOut)
	}
	m.flush()
	if m.full && errors.Is(err, errTooMuch) { // what it read counts
		err = nil
	}
	if err != nil {
		reason := reasonNoRun
		switch {
		case off && unanswered(ctx, err):
			reason = reasonOff
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return all(stateRun{Reason: fmt.Sprintf(reasonLogSlow, k.Source, name), Found: clip("error: " + err.Error()), err: err})
		case errors.Is(err, errUnreachable):
			reason = reasonNoReach
		case errors.Is(err, errTooMuch):
			reason = reasonTooMuch
		}
		return all(stateRun{Reason: fmt.Sprintf(reason, name), Found: clip("error: " + err.Error()), err: err})
	}
	// ausearch exits 1 when the window holds no event.
	none := k.Source == "auditd" && exit == 1 && (m.noMatches || strings.Contains(errOut.String(), "<no matches>"))
	if exit != 0 && !none {
		return all(stateRun{Reason: fmt.Sprintf(reasonNoLog, k.Source, name), Found: clip(fmt.Sprintf("exit %d\n%s", exit, strings.TrimSpace(errOut.String())))})
	}
	for _, p := range m.pats {
		found := fmt.Sprintf("%d matching events of %d read since %s UTC", p.matches, m.events, w.since.Time.UTC().Format(time.DateTime))
		if !w.until.IsZero() {
			found += fmt.Sprintf(" up to the Submit at %s UTC", w.until.UTC().Format(time.DateTime))
		}
		if vm.Windows {
			found = fmt.Sprintf("%d matching events of %d read from the %s log after record %d, where it stood at deploy", p.matches, m.events, winLogs[k.Source], after)
			if end >= 0 {
				found += fmt.Sprintf(", up to record %d, where it stood at the Submit", end)
			}
		}
		for _, e := range p.shown {
			found += "\n----\n" + e
		}
		run := stateRun{Matched: p.matches > 0, Found: clip(found)}
		if m.full && p.matches == 0 {
			run.Reason = fmt.Sprintf(reasonLogBig, k.Source, name)
		}
		out[p.key] = run
	}
	return out
}

// pattern is one events Check's pattern, the events it matched, and the first few of them.
type pattern struct {
	key     string
	re      *regexp.Regexp
	matches int
	shown   []string
}

// matcher reads a log query's answer as it streams in, one event at a time, and counts the events matching each
// pattern, keeping the first few. It reads at most maxLogRead bytes, and maxEntry of one event (full: it stopped there).
type matcher struct {
	source string
	pats   []*pattern

	line      []byte   // the line being read
	event     []string // auditd: the records of the event being read
	size      int      // about what they take
	uid       string   // the grader's uid (journal) or SID (Windows), from the answer's first line
	name      string   // Windows: the grader's account as DOMAIN\name, from the answer's first line
	sessions  graderSessions
	started   bool
	read      int
	full      bool
	noMatches bool // ausearch said "<no matches>"

	events int
}

func (m *matcher) Write(p []byte) (int, error) {
	n := len(p)
	if m.full {
		return n, nil
	}
	if m.read+len(p) > maxLogRead {
		p, m.full = p[:maxLogRead-m.read], true
	}
	m.read += len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if len(m.line)+max(i, 0) > maxEntry || m.size > maxEntry {
			m.full = true
			break
		}
		if i < 0 {
			m.line = append(m.line, p...)
			break
		}
		m.line = append(m.line, p[:i]...)
		m.readLine(string(m.line))
		m.line, p = m.line[:0], p[i+1:]
	}
	return n, nil
}

// flush ends the last event once the answer is read; a line cut by the cap is dropped.
func (m *matcher) flush() {
	if len(m.line) > 0 && !m.full {
		m.readLine(string(m.line))
	}
	m.line = nil
	m.endEvent()
}

func (m *matcher) readLine(l string) {
	l = strings.TrimRight(l, "\r")
	if m.source == "journal" && !m.started { // the grader's uid
		m.uid, m.started = strings.TrimSpace(l), true
		return
	}
	if (m.source == "journal" || m.source == "auditd") && !m.sessions.read {
		m.sessions.add(l)
		return
	}
	if m.source == "auditd" {
		switch {
		case l == "----": // ausearch puts it before each event
			m.endEvent()
			m.started = true
		case l == "<no matches>":
			m.noMatches = true
		case m.started && l != "":
			m.event = append(m.event, l)
			m.size += len(l) + 16 // and what holding a line takes
		}
		return
	}
	if winLogs[m.source] != "" {
		if !m.started { // the grader's SID and account name
			m.uid, m.name, _ = strings.Cut(strings.TrimSpace(l), "\t")
			m.started = true
		} else if text, ok := m.winEvent(l); ok {
			m.match(text)
		}
		return
	}
	if text, ok := m.journalEntry(l); ok {
		m.match(text)
	}
}

func (m *matcher) endEvent() {
	if len(m.event) > 0 && !m.graderAudit(m.event) {
		m.match(strings.Join(m.event, "\n"))
	}
	m.event, m.size = m.event[:0], 0
}

func (m *matcher) match(text string) {
	m.events++
	for _, p := range m.pats {
		if !p.re.MatchString(text) {
			continue
		}
		p.matches++
		if len(p.shown) < maxShown {
			s := text
			if len(s) > maxShownEvent {
				s = strings.ToValidUTF8(s[:maxShownEvent], "") + "..."
			}
			p.shown = append(p.shown, s)
		}
	}
}

// Fields of an audit record as "ausearch -i" prints them, the first of each in a record, which come before any
// text a process gives: its time (in UTC), the process and its parent, and the accounts it ran in and as.
var (
	auditTime = regexp.MustCompile(`msg=audit\((\d\d/\d\d/\d\d \d\d:\d\d:\d\d)`)
	auditPID  = regexp.MustCompile(` pid=(\d+)`)
	auditPPID = regexp.MustCompile(` ppid=(\d+)`)
	auditAuid = regexp.MustCompile(` auid=(\S+)`)
	auditUID  = regexp.MustCompile(` uid=(\S+)`)
)

// graderAudit: the auditd event is the grader's own, by its account only: run in its login (auid) or as it (uid),
// or before its login had a uid by the process that led one of its sessions (sshd authenticating it and running
// unix_chkpwd), or by a child of it. Never by a name in a command line or other text, which a Trainee could write.
func (m *matcher) graderAudit(records []string) bool {
	for _, rec := range records {
		typ, _, _ := strings.Cut(strings.TrimPrefix(rec, "type="), " ")
		if typ != "SYSCALL" && !strings.HasPrefix(typ, "USER_") && !strings.HasPrefix(typ, "CRED_") && typ != "LOGIN" {
			continue
		}
		field := func(re *regexp.Regexp) string {
			if f := re.FindStringSubmatch(rec); f != nil {
				return f[1]
			}
			return ""
		}
		auid := field(auditAuid)
		if auid == graderUser || field(auditUID) == graderUser {
			return true
		}
		at, err := time.Parse("01/02/06 15:04:05", field(auditTime))
		if auid == "unset" && err == nil && (m.sessions.led(field(auditPID), at.UnixMicro()) || m.sessions.led(field(auditPPID), at.UnixMicro())) {
			return true
		}
	}
	return false
}

// winEvent reads one line of winEventsCommand's answer as the text a pattern is matched against: its time in UTC,
// event ID, and message. ok is false for the grader's own events, by its account only: an account of
// the event is the grader's SID, or its full DOMAIN\name where the event gives no SID (Sysmon's User); and for a
// line that is not an event.
func (m *matcher) winEvent(l string) (text string, ok bool) {
	f := strings.SplitN(l, "\t", 5)
	if len(f) < 5 {
		return "", false
	}
	for _, who := range strings.Split(f[3], ",") {
		if (m.uid != "" && who == m.uid) || (m.name != "" && strings.EqualFold(who, m.name)) {
			return "", false
		}
	}
	return f[1] + " " + f[2] + ": " + f[4], true
}

// graderSessions are the grader's sessions in the window, from logind's entries about them (sessionsCommand).
type graderSessions struct {
	read    bool                // the line "#" after them was read
	leaders map[string][2]int64 // the processes that led them, and the first and last time logind named each
	ids     map[string]bool     // their session IDs
}

// sessionLeeway is how long before logind names a session's leader, and after, the leader counts as the grader's:
// sshd logs the login just before logind starts the session, and closes it just before logind removes it.
const sessionLeeway = time.Minute

// add reads one line of sessionsCommand's answer. Only logind's own entries count: journald sets _SYSTEMD_UNIT and
// _UID, which no other process can.
func (s *graderSessions) add(l string) {
	if l == "#" {
		s.read = true
		return
	}
	var e struct {
		Time    string `json:"__REALTIME_TIMESTAMP"`
		Unit    string `json:"_SYSTEMD_UNIT"`
		UID     string `json:"_UID"`
		User    string `json:"USER_ID"`
		Leader  string `json:"LEADER"`
		Session string `json:"SESSION_ID"`
	}
	if json.Unmarshal([]byte(l), &e) != nil || e.Unit != "systemd-logind.service" || e.UID != "0" || e.User != graderUser {
		return
	}
	at, _ := strconv.ParseInt(e.Time, 10, 64)
	if s.leaders == nil {
		s.leaders, s.ids = map[string][2]int64{}, map[string]bool{}
	}
	if e.Leader != "" {
		span, ok := s.leaders[e.Leader]
		if !ok {
			span = [2]int64{at, at}
		}
		s.leaders[e.Leader] = [2]int64{min(span[0], at), max(span[1], at)}
	}
	if e.Session != "" {
		s.ids[e.Session] = true
	}
}

// led: the process pid led one of the grader's sessions around the time at, in Unix microseconds.
func (s *graderSessions) led(pid string, at int64) bool {
	span, ok := s.leaders[pid]
	return ok && at >= span[0]-sessionLeeway.Microseconds() && at <= span[1]+sessionLeeway.Microseconds()
}

// graderEntry: the journal entry is the grader's own, by its account only, from the fields journald sets
// (the process's login uid, uid, PID, and unit) and those logind and systemd set about the grader's sessions: in its
// login or run as it; logged by the process leading one of its sessions before that had a login uid (sshd logging
// its SSH login); logind about its sessions; systemd (PID 1) about its session scopes and per-user units. Never by
// a name in the message, which a Trainee could write.
func (m *matcher) graderEntry(loginUID, uid, pid, service, user, unit string, at int64) bool {
	switch {
	case m.uid != "" && (loginUID == m.uid || uid == m.uid):
		return true
	case loginUID == "" && m.sessions.led(pid, at):
		return true
	case service == "systemd-logind.service" && uid == "0" && user == graderUser:
		return true
	case pid == "1" && unit != "":
		if s, ok := strings.CutPrefix(unit, "session-"); ok && m.sessions.ids[strings.TrimSuffix(s, ".scope")] {
			return true
		}
		return m.uid != "" && slices.Contains([]string{"user@" + m.uid + ".service", "user-runtime-dir@" + m.uid + ".service", "user-" + m.uid + ".slice", "run-user-" + m.uid + ".mount"}, unit)
	}
	return false
}

// journalEntry reads one "journalctl -o json" line as the text a pattern is matched against: its time in UTC,
// program, and message. ok is false for the grader's own entries and for a line that is not an entry.
func (m *matcher) journalEntry(l string) (text string, ok bool) {
	var e struct {
		Time     string          `json:"__REALTIME_TIMESTAMP"`
		Comm     string          `json:"_COMM"`
		PID      string          `json:"_PID"`
		UID      string          `json:"_UID"`
		LoginUID string          `json:"_AUDIT_LOGINUID"`
		Service  string          `json:"_SYSTEMD_UNIT"`
		User     string          `json:"USER_ID"`
		Unit     string          `json:"UNIT"`
		Message  json.RawMessage `json:"MESSAGE"`
	}
	if json.Unmarshal([]byte(l), &e) != nil {
		return "", false
	}
	var msg string
	if json.Unmarshal(e.Message, &msg) != nil {
		var raw []byte // a message that is not UTF-8 comes as an array of its bytes
		var nums []int
		if json.Unmarshal(e.Message, &nums) == nil {
			for _, n := range nums {
				raw = append(raw, byte(n))
			}
		}
		msg = strings.ToValidUTF8(string(raw), "?")
	}
	us, _ := strconv.ParseInt(e.Time, 10, 64)
	if m.graderEntry(e.LoginUID, e.UID, e.PID, e.Service, e.User, e.Unit, us) {
		return "", false
	}
	at := e.Time
	if us != 0 {
		at = time.UnixMicro(us).UTC().Format(time.RFC3339)
	}
	return at + " " + e.Comm + ": " + msg, true
}
