package fakevm

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/rc4"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/crypto/md4" //nolint:staticcheck // NTLMv2 is built on MD4 (MS-NLMP 3.3.1)
)

// The fake Range VM answers WinRM too, as a Windows VM of a Ludus Range does: HTTPS on 5986, NTLM with message
// encryption, as the grader's WinRM client speaks it. The NTLM side follows MS-NLMP and MS-WSMV, after the test
// server in github.com/masterzen/winrm (encryption_ntlm_test.go); only what the client uses is here.

// WinEvent is one Windows event log record as the grader's query prints it.
type WinEvent struct {
	Record int64     // EventRecordID, counting up in its log
	ID     int       // event ID
	At     time.Time // TimeCreated, in UTC
	Who    string    // the accounts of the event: UserId, SubjectUserSid, TargetUserSid, User, SubjectUserName, TargetUserName, comma-separated
	Text   string    // the rendered message
}

// GraderSID is the grader account's SID on the fake Windows VM.
const GraderSID = "S-1-5-21-1004336348-1177238915-682003330-1001"

// serveWinRM serves WinRM on l for the fake VM.
func (vm *VM) serveWinRM(l net.Listener) {
	srv := httptest.NewUnstartedServer(nil)
	srv.Listener.Close()
	srv.Listener = l
	type connKey struct{}
	srv.Config.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
		return context.WithValue(ctx, connKey{}, &ntlmConn{})
	}
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vm.winrm(w, r, r.Context().Value(connKey{}).(*ntlmConn))
	})
	srv.StartTLS()
}

// ntlmConn is NTLM's state on one connection: the challenge sent, then the session once authenticated.
type ntlmConn struct {
	challenge [8]byte
	session   *ntlmSession
	shells    map[string]string // command id to the PowerShell it ran
	outputs   map[string]Answer
}

const (
	ntlmChallengeFlags = 0x00000001 | 0x00000200 | 0x00000010 | 0x00000020 | 0x00080000 | 0x20000000 | 0x40000000 // unicode, NTLM, sign, seal, ESS, 128, key exchange
	soapEnvelope       = `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:rsp="http://schemas.microsoft.com/wbem/wsman/1/windows/shell"><s:Header><a:Action>%s</a:Action></s:Header><s:Body>%s</s:Body></s:Envelope>`
	shellNS            = "http://schemas.microsoft.com/wbem/wsman/1/windows/shell"
)

var (
	soapAction  = regexp.MustCompile(`<a:Action[^>]*>([^<]+)</a:Action>`)
	soapCommand = regexp.MustCompile(`<rsp:Command><!\[CDATA\[powershell.exe -EncodedCommand ([A-Za-z0-9+/=]+)\]\]></rsp:Command>`)
	soapCmdID   = regexp.MustCompile(`CommandId="([^"]+)"`)
)

func (vm *VM) winrm(w http.ResponseWriter, r *http.Request, c *ntlmConn) {
	if auth, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Negotiate "); ok {
		token, _ := base64.StdEncoding.DecodeString(auth)
		if len(token) < 12 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch binary.LittleEndian.Uint32(token[8:12]) {
		case 1:
			rand.Read(c.challenge[:])
			w.Header().Set("WWW-Authenticate", "Negotiate "+base64.StdEncoding.EncodeToString(ntlmChallenge(c.challenge)))
			w.WriteHeader(http.StatusUnauthorized)
		case 3:
			vm.mu.Lock()
			password, known := vm.WinPasswords[vm.winFrom[r.RemoteAddr]]
			vm.mu.Unlock()
			s, err := ntlmAuthenticate(token, c.challenge, "guildhallgrader", password)
			if err != nil || !known {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			c.session, c.shells, c.outputs = s, map[string]string{}, map[string]Answer{}
		}
		return
	}
	if c.session == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(r.Body)
	req, err := c.session.decrypt(body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	action := soapAction.FindSubmatch(req)
	if action == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var reply string
	switch a := string(action[1]); a {
	case "http://schemas.xmlsoap.org/ws/2004/09/transfer/Create":
		vm.mu.Lock()
		vm.shells++
		vm.mu.Unlock()
		reply = fmt.Sprintf(soapEnvelope, "http://schemas.xmlsoap.org/ws/2004/09/transfer/CreateResponse", "<rsp:Shell><rsp:ShellId>fake-shell</rsp:ShellId></rsp:Shell>")
	case shellNS + "/Command":
		m := soapCommand.FindSubmatch(req)
		if m == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		raw, _ := base64.StdEncoding.DecodeString(string(m[1]))
		u := make([]uint16, len(raw)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(raw[2*i:])
		}
		script := strings.TrimPrefix(string(utf16.Decode(u)), "$ProgressPreference = 'SilentlyContinue';")
		vm.mu.Lock()
		hold := vm.Hold
		vm.mu.Unlock()
		// Grading waits on hold; reading where the logs stand (at deploy, at Submit) does not.
		if hold != nil && (!psMarks.MatchString(script) || strings.Contains(script, "-ListLog")) {
			<-hold
		}
		vm.mu.Lock()
		vm.Ran = append(vm.Ran, script)
		out := vm.powershell(script)
		vm.mu.Unlock()
		id := rand.Text()
		c.outputs[id] = out
		reply = fmt.Sprintf(soapEnvelope, shellNS+"/CommandResponse", "<rsp:CommandResponse><rsp:CommandId>"+id+"</rsp:CommandId></rsp:CommandResponse>")
	case shellNS + "/Receive":
		m := soapCmdID.FindSubmatch(req)
		if m == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		id := string(m[1])
		out, errOut, _ := strings.Cut(c.outputs[id].Out, "\x00stderr\x00")
		reply = fmt.Sprintf(soapEnvelope, shellNS+"/ReceiveResponse", fmt.Sprintf(`<rsp:ReceiveResponse><rsp:Stream Name="stdout" CommandId="%[1]s">%[2]s</rsp:Stream><rsp:Stream Name="stderr" CommandId="%[1]s">%[3]s</rsp:Stream><rsp:CommandState CommandId="%[1]s" State="%[4]s/CommandState/Done"><rsp:ExitCode>%[5]d</rsp:ExitCode></rsp:CommandState></rsp:ReceiveResponse>`,
			id, base64.StdEncoding.EncodeToString([]byte(out)), base64.StdEncoding.EncodeToString([]byte(errOut)), shellNS, c.outputs[id].Exit))
	default: // Signal, Delete
		if strings.HasSuffix(a, "/transfer/Delete") {
			vm.mu.Lock()
			vm.shells--
			vm.mu.Unlock()
		}
		reply = fmt.Sprintf(soapEnvelope, a+"Response", "")
	}
	switch flood := vm.flood(); flood {
	case "body", "gzip", "drip":
		w.Header().Set("Content-Type", `multipart/encrypted;protocol="application/HTTP-SPNEGO-session-encrypted";boundary="Encrypted Boundary"`)
		out := http.NewResponseController(w)
		if flood == "gzip" {
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			vm.pour("x", func(b []byte) error { _, err := z.Write(b); return err })
			return
		}
		vm.pour("x", func(b []byte) error {
			if flood == "drip" {
				b = b[:1]
				time.Sleep(100 * time.Millisecond)
			}
			w.Write(b)
			return cmp.Or(out.Flush(), r.Context().Err())
		})
		return
	}
	if vm.flood() == "names" { // small, and large once parsed: every element is below every name
		names := new(strings.Builder)
		for i := range 2000 {
			fmt.Fprintf(names, ` xmlns:n%d="u"`, i)
		}
		reply = "<r" + names.String() + ">" + strings.Repeat("<a/>", 10_000) + "</r>"
	}
	enc := c.session.encrypt([]byte(reply))
	w.Header().Set("Content-Type", `multipart/encrypted;protocol="application/HTTP-SPNEGO-session-encrypted";boundary="Encrypted Boundary"`)
	w.Write(enc)
}

// The grader's PowerShell the fake understands: the newest record of each log, and a log's events after a record.
var (
	psMarks = regexp.MustCompile(`-MaxEvents 1`)
	psLog   = regexp.MustCompile(`-LogName '([^']+)'`)
	psAfter = regexp.MustCompile(`EventRecordID>(\d+)`)
	psUpTo  = regexp.MustCompile(`EventRecordID<=(\d+)`)
	psID    = regexp.MustCompile(`EventID=(\d+)`)
	psLogs  = regexp.MustCompile(`'([A-Za-z-]+(?:/Operational)?)'`)
)

// powershell answers a grader script from the canned Windows logs, as the real script prints them: a missing log
// says so on stderr with exit 1 (stdout and stderr are split at "\x00stderr\x00"). Called with mu held.
func (vm *VM) powershell(script string) Answer {
	if a, ok := vm.Answers[script]; ok {
		return a
	}
	newest := func(log string) int64 {
		var n int64
		for _, e := range vm.WinLogs[log] {
			n = max(n, e.Record)
		}
		return n
	}
	switch {
	case strings.Contains(script, "-ListLog"):
		return vm.winTraces(script)
	case psMarks.MatchString(script) && vm.MarksFault != "":
		return Answer{"\x00stderr\x00" + vm.MarksFault + "\n", 1}
	case psMarks.MatchString(script):
		var out strings.Builder
		for _, m := range psLogs.FindAllStringSubmatch(script, -1) {
			fmt.Fprintf(&out, "%s\t%d\n", m[1], newest(m[1]))
		}
		return Answer{out.String(), 0}
	case psAfter.MatchString(script):
		log := psLog.FindStringSubmatch(script)[1]
		if _, ok := vm.WinLogs[log]; !ok && vm.NoLogs {
			return Answer{"\x00stderr\x00Get-WinEvent : There is not an event log on the localhost computer that matches \"" + log + "\".\n", 1}
		}
		after, _ := strconv.ParseInt(psAfter.FindStringSubmatch(script)[1], 10, 64)
		upTo := int64(1 << 62)
		if m := psUpTo.FindStringSubmatch(script); m != nil {
			upTo, _ = strconv.ParseInt(m[1], 10, 64)
		}
		id := -1
		if m := psID.FindStringSubmatch(script); m != nil {
			id, _ = strconv.Atoi(m[1])
		}
		out := GraderSID + "\tDC01\\guildhallgrader\n"
		for _, e := range vm.WinLogs[log] {
			if e.Record > after && e.Record <= upTo && (id < 0 || e.ID == id) {
				out += fmt.Sprintf("%d\t%s\t%d\t%s\t%s\n", e.Record, e.At.UTC().Format("2006-01-02T15:04:05.0000000Z"), e.ID, e.Who, e.Text)
			}
		}
		return Answer{out, 0}
	}
	return Answer{"\x00stderr\x00The term is not recognized as the name of a cmdlet.\n", 1}
}

// psTraceLog is one log the grader's query for interrupted logging asks about: its name, the record it stood at at
// deploy, the record it stood at at Submit (-1: none), and the event IDs it asks for.
var psTraceLog = regexp.MustCompile(`@\('([^']+)',(\d+),(-?\d+),'([^']*)'\)`)

// winTraces answers the grader's query for interrupted logging, as the real script prints it: per log a line with
// its oldest and newest record (or "gone" for a log not in winLogs), then the trace events after the mark: the IDs
// asked for, and System 7036 naming Sysmon64. Called with mu held.
func (vm *VM) winTraces(script string) Answer {
	var out strings.Builder
	for _, m := range psTraceLog.FindAllStringSubmatch(script, -1) {
		log, ids := m[1], psID.FindAllStringSubmatch(m[4], -1)
		after, _ := strconv.ParseInt(m[2], 10, 64)
		upTo, _ := strconv.ParseInt(m[3], 10, 64)
		if upTo < 0 {
			upTo = 1 << 62
		}
		events, ok := vm.WinLogs[log]
		if !ok {
			fmt.Fprintf(&out, "#\t%s\tgone\n", log)
			continue
		}
		oldest, newest := "", ""
		for i, e := range events {
			if i == 0 {
				oldest = fmt.Sprint(e.Record)
			}
			newest = fmt.Sprint(e.Record)
		}
		fmt.Fprintf(&out, "#\t%s\t%s\t%s\n", log, oldest, newest)
		if vm.TraceFault == "cut" {
			return Answer{out.String(), 0}
		}
		for _, e := range events {
			asked := log == "System" && e.ID == 7036 && strings.Contains(e.Text, "Sysmon64")
			for _, id := range ids {
				asked = asked || id[1] == fmt.Sprint(e.ID)
			}
			if e.Record > after && e.Record <= upTo && asked {
				fmt.Fprintf(&out, "%s\t%d\t%s\n", log, e.ID, e.Text)
			}
		}
	}
	out.WriteString("#\tend\n")
	return Answer{out.String(), 0}
}

// ntlmChallenge is a CHALLENGE_MESSAGE (MS-NLMP 2.2.1.2) with no target name or info.
func ntlmChallenge(challenge [8]byte) []byte {
	b := new(bytes.Buffer)
	b.WriteString("NTLMSSP\x00")
	for _, v := range []any{uint32(2), uint16(0), uint16(0), uint32(48), uint32(ntlmChallengeFlags), challenge, uint64(0), uint16(0), uint16(0), uint32(48)} {
		binary.Write(b, binary.LittleEndian, v)
	}
	return b.Bytes()
}

func hmacMD5(key []byte, data ...[]byte) []byte {
	h := hmac.New(md5.New, key)
	for _, d := range data {
		h.Write(d)
	}
	return h.Sum(nil)
}

func utf16le(s string) []byte {
	b := new(bytes.Buffer)
	binary.Write(b, binary.LittleEndian, utf16.Encode([]rune(s)))
	return b.Bytes()
}

// ntlmAuthenticate checks an AUTHENTICATE_MESSAGE (MS-NLMP 2.2.1.3) against the account and its password, as
// NTLMv2 does, and returns the session it sets up.
func ntlmAuthenticate(msg []byte, challenge [8]byte, user, password string) (*ntlmSession, error) {
	if len(msg) < 64 || string(msg[:8]) != "NTLMSSP\x00" {
		return nil, errors.New("not an NTLM message")
	}
	field := func(i int) []byte { // the i-th of LmChallengeResponse, NtChallengeResponse, Domain, User, Workstation, SessionKey
		at := 12 + 8*i
		n, off := int(binary.LittleEndian.Uint16(msg[at:])), int(binary.LittleEndian.Uint32(msg[at+4:]))
		if off+n > len(msg) {
			return nil
		}
		return msg[off : off+n]
	}
	nt, domain, name, encKey := field(1), field(2), field(3), field(5)
	if !bytes.Equal(name, utf16le(user)) || len(nt) < 16 || len(encKey) != 16 {
		return nil, errors.New("refused")
	}
	h := md4.New()
	h.Write(utf16le(password))
	v2 := hmacMD5(h.Sum(nil), utf16le(strings.ToUpper(user)), domain)
	proof := hmacMD5(v2, challenge[:], nt[16:])
	if !hmac.Equal(proof, nt[:16]) {
		return nil, errors.New("wrong password")
	}
	kek, _ := rc4.NewCipher(hmacMD5(v2, proof))
	key := make([]byte, 16)
	kek.XORKeyStream(key, encKey)
	derive := func(magic string) []byte {
		s := md5.Sum(append(append([]byte{}, key...), append([]byte(magic), 0)...))
		return s[:]
	}
	out, _ := rc4.NewCipher(derive("session key to server-to-client sealing key magic constant"))
	in, _ := rc4.NewCipher(derive("session key to client-to-server sealing key magic constant"))
	return &ntlmSession{out: out, in: in, outSign: derive("session key to server-to-client signing key magic constant"), inSign: derive("session key to client-to-server signing key magic constant")}, nil
}

// ntlmSession seals the server's messages and unseals the client's (MS-NLMP 3.4, with key exchange).
type ntlmSession struct {
	out, in         *rc4.Cipher
	outSign, inSign []byte
	outSeq, inSeq   uint32
}

const mimeBoundary = "--Encrypted Boundary"

// encrypt seals a SOAP message into the MIME body MS-WSMV 2.2.9.1 gives, in one part.
func (s *ntlmSession) encrypt(msg []byte) []byte {
	seq := binary.LittleEndian.AppendUint32(nil, s.outSeq)
	s.outSeq++
	sealed := make([]byte, len(msg))
	s.out.XORKeyStream(sealed, msg)
	sum := make([]byte, 8)
	s.out.XORKeyStream(sum, hmacMD5(s.outSign, seq, msg)[:8])
	sig := append(append([]byte{1, 0, 0, 0}, sum...), seq...)
	b := new(bytes.Buffer)
	fmt.Fprintf(b, "%s\r\n\tContent-Type: application/HTTP-SPNEGO-session-encrypted\r\n\tOriginalContent: type=application/soap+xml;charset=UTF-8;Length=%d\r\n%s\r\n\tContent-Type: application/octet-stream\r\n", mimeBoundary, len(msg), mimeBoundary)
	binary.Write(b, binary.LittleEndian, uint32(len(sig)))
	b.Write(sig)
	b.Write(sealed)
	b.WriteString(mimeBoundary + "--\r\n")
	return b.Bytes()
}

// decrypt unseals a client's MIME body, of one part or several, checking each part's signature.
func (s *ntlmSession) decrypt(body []byte) ([]byte, error) {
	var msg []byte
	const octet = "\tContent-Type: application/octet-stream\r\n"
	for _, part := range bytes.Split(body, []byte(mimeBoundary+"\r\n")) {
		data, ok := bytes.CutPrefix(part, []byte(octet))
		if !ok {
			continue
		}
		data = bytes.TrimSuffix(data, []byte(mimeBoundary+"--\r\n"))
		if len(data) < 20 {
			return nil, errors.New("short part")
		}
		sig, sealed := data[4:20], data[20:]
		plain := make([]byte, len(sealed))
		s.in.XORKeyStream(plain, sealed)
		seq := binary.LittleEndian.AppendUint32(nil, s.inSeq)
		s.inSeq++
		sum := make([]byte, 8)
		s.in.XORKeyStream(sum, hmacMD5(s.inSign, seq, plain)[:8])
		if !bytes.Equal(sig, append(append([]byte{1, 0, 0, 0}, sum...), seq...)) {
			return nil, errors.New("bad signature")
		}
		msg = append(msg, plain...)
	}
	return msg, nil
}
