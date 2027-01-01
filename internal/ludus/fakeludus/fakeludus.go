// Package fakeludus is a fake Ludus API server for tests. It follows the Ludus
// OpenAPI spec at tag 2.3.11 for the calls Guildhall makes, and records every
// request it receives.
package fakeludus

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/ludus"
)

const Key = "guildhall.fake-ludus-admin-key"

// RootKey is the Ludus host's ROOT key, which Ludus takes for user actions only.
const RootKey = "ROOT.fake-ludus-root-key"

type Call struct {
	Method, Path string
	Query        url.Values
	KeyOK        bool // the request carried a key of the server's
}

// Range is a Range on the fake, with what Guildhall sent for it.
type Range struct {
	ludus.Range
	Owner     string // the Ludus userID with access
	Config    string // the last range config written
	Log       string
	Grants    []string // users the Range is assigned to, besides its owner
	Snapshots []string // names of the snapshots of the whole Range
}

type Server struct {
	URL  string
	srv  *httptest.Server
	gone atomic.Bool
	life int // guarded by mu: which server this is, as RotateCertificate puts another in its place

	mu           sync.Mutex
	version      string
	admin        bool
	entitlements []string
	calls        []Call
	redirect     string
	cert         *tls.Certificate
	keys         map[string]string // key to userID
	users        []ludus.User      // besides the admin key's own user
	emails       map[string]string // userID to email; Ludus keeps emails unique and frees one on delete
	ranges       map[string]*Range
	reserved     []int                    // reserved_range_numbers
	defaultRange bool                     // create_default_range
	defaults     map[string]string        // a user's default Range when changed from the one named after it, by userID
	holds        map[string]chan struct{} // a path whose next call waits until its channel closes
	failOnce     map[string]int           // "METHOD path?userID" whose next call answers this status
	failTimes    map[string]int           // "METHOD path?userID" whose next calls answer 500, this many
	hidden       map[string]bool          // Ranges /range/all leaves out
	held         chan string              // the path of each call that started waiting
	raceNumber   int                      // a create with this number loses a race to another create
	templates    map[string]string        // name to "built", "building", or "" (listed, not built)
	installs     []Install
	tickets      map[string]string // console ticket to the VM name it opens
	usedTickets  map[string]bool
	userRoles    map[string][]string   // a Ludus user's own roles, by userID
	userColls    map[string][]string   // a Ludus user's own collections, by userID
	ownVers      map[string]string     // "userID name" of a user's own collection to the version Ludus reports (see SetUserCollection)
	making       map[string]string     // the names of the Ludus users a held request is making, by ID
	statusHolds  map[string]statusHold // Ranges whose next status read waits for a release
	requestHolds map[string]statusHold // "METHOD path" of a next request that waits for a release
	stallRange   chan struct{}         // while set, every GET /range waits until it closes or the caller gives up
	failDelete   map[string]bool       // Ranges whose next delete answers "pool is not empty"
	noProcess    map[string]int        // how many aborts find no process of the Range's deploy
	outlived     []string              // Ranges deleted while their deploy ran, which goes on making VMs nobody owns
	stallDelete  map[string]bool       // Ranges whose next delete never answers and changes nothing
	failRollback map[string]bool       // Ranges whose next rollback fails on every VM
	globalRoles  []string              // global roles installed outside Guildhall
	globalVers   map[string]string     // "kind name" of a global role or collection to the version Ludus reports, changed outside Guildhall
	sources      map[string][]byte     // uploaded sources, by ID: their archives
	packerDirs   map[string]bool       // top folders of uploaded templates in the admin's packer folder
	packerFiles  map[string]string     // an uploaded template's packer file, by template name, as root/path
	wireGuard    string                // every user's WireGuard config; empty is one with no real keys
	builtins     []string              // templates the server ships with, which a source may not replace

	slowSave time.Duration       // how long each call takes to save its user, as SlowSaves set it
	stale    map[string][]string // the Ranges that are gone and that a user's record still names, by userID

	// Range creations in flight, outside mu: Ludus 2.3.11 runs ifup for the new bridge inside the call,
	// and two at once can leave a bridge down. slowCreate makes each one last long enough to overlap.
	slowCreate             time.Duration
	lost                   map[string]statusHold // "METHOD path" of a next request whose answer is lost
	during                 func(call string)     // runs as each request arrives
	creating, mostCreating atomic.Int32
}

// SetDefaultRange makes the Range the user's default, as ludus range default does for any Range the user may reach.
func (s *Server) SetDefaultRange(userID, rangeID string) {
	s.mu.Lock()
	s.defaults[userID] = rangeID
	s.mu.Unlock()
}

// Hold makes the next call to path wait, once it has been logged, until release is called. Held receives the path
// as that call starts waiting.
func (s *Server) Hold(path string) (release func()) {
	ch := make(chan struct{})
	s.mu.Lock()
	s.holds[path] = ch
	s.mu.Unlock()
	return sync.OnceFunc(func() { close(ch) })
}

// Held is where Hold's calls report that they are waiting.
func (s *Server) Held() <-chan string { return s.held }

// SlowCreates makes every Range creation take d, so that two sent together would overlap.
func (s *Server) SlowCreates(d time.Duration) { s.mu.Lock(); s.slowCreate = d; s.mu.Unlock() }

// MostCreatesAtOnce is the most Range creations that were in flight together.
func (s *Server) MostCreatesAtOnce() int { return int(s.mostCreating.Load()) }

// SlowSaves makes every call take twice d between reading its user and saving them, so that calls at the same moment
// overlap. Ludus 2.3.11 saves the whole record with each call (updateLastActiveTimeAndLog in middleware.go): one that
// overlaps the removal of a Range writes it back, and from then on Ludus answers 500 to all that user asks.
func (s *Server) SlowSaves(d time.Duration) { s.mu.Lock(); s.slowSave = d; s.mu.Unlock() }

// Stale makes the record of a Ludus user name a Range that is gone, as an overlap outside Guildhall would.
func (s *Server) Stale(userID string) {
	s.mu.Lock()
	s.stale[userID] = append(s.stale[userID], "a Range that is gone")
	s.mu.Unlock()
}

// Repair takes what is gone out of every user's record, as an Admin does on the Ludus host.
func (s *Server) Repair() { s.mu.Lock(); clear(s.stale); s.mu.Unlock() }

// StaleUsers names the users whose record names a Range that is gone, so that Ludus refuses all they ask.
func (s *Server) StaleUsers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.stale))
}

// heldLocked is the Ranges the record of a user names: those they own and those assigned to them.
func (s *Server) heldLocked(userID string) map[*Range]bool {
	held := map[*Range]bool{}
	for _, x := range s.ranges {
		if x.Owner == userID || slices.Contains(x.Grants, userID) {
			held[x] = true
		}
	}
	return held
}

// saveLocked saves the record of a user as it was read at the start of a call, and reports whether Ludus takes it. Of a
// Range it names that is gone by the check, nothing is saved. One removed between the check and the save is written back.
func (s *Server) saveLocked(userID string) bool {
	if len(s.stale[userID]) > 0 {
		return false
	}
	if s.slowSave == 0 {
		return true // read and saved at one moment, so nothing changes
	}
	there := func(x *Range) bool { return s.ranges[x.RangeID] == x }
	wait := func() { d := s.slowSave; s.mu.Unlock(); time.Sleep(d); s.mu.Lock() }
	read := s.heldLocked(userID)
	wait()
	for x := range read {
		if !there(x) {
			return false
		}
	}
	wait()
	now := s.heldLocked(userID)
	for x := range read {
		switch {
		case !there(x):
			s.stale[userID] = append(s.stale[userID], x.RangeID)
		case !now[x]: // taken away meanwhile
			x.Grants = append(x.Grants, userID)
		}
	}
	for x := range now {
		if !read[x] { // given meanwhile
			if x.Owner == userID {
				x.Owner = ""
			}
			x.Grants = slices.DeleteFunc(x.Grants, func(u string) bool { return u == userID })
		}
	}
	return true
}

// Install is one global role or collection install, or template install from a source, Guildhall asked for.
type Install struct {
	Kind, Name, Version string
	Files               map[string]string // an uploaded role's or template's files by path inside it; nil for galaxy
	Global, Force       bool
}

// DropGrant takes userID's access to the Range away, as an operator might.
func (s *Server) DropGrant(rangeID, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.ranges[rangeID]
	g.Grants = slices.DeleteFunc(g.Grants, func(x string) bool { return x == userID })
}

// AddKey makes the Ludus user userID, whose API key is key.
func (s *Server) AddKey(key, userID string, admin bool) {
	s.AddUser(userID, admin)
	s.mu.Lock()
	s.keys[key] = userID
	s.mu.Unlock()
}

// DropKey makes a key invalid, as making a new one for its user does.
func (s *Server) DropKey(key string) { s.mu.Lock(); delete(s.keys, key); s.mu.Unlock() }

// SetWireGuard makes conf every user's WireGuard config.
func (s *Server) SetWireGuard(conf string) { s.mu.Lock(); s.wireGuard = conf; s.mu.Unlock() }

// WireGuardKey is the private key of every WireGuard config the fake hands out: "fake-private-key-of-the-fake-lud", in
// the form wg takes.
const WireGuardKey = "ZmFrZS1wcml2YXRlLWtleS1vZi10aGUtZmFrZS1sdWQ="

// WireGuardServer is the public key of the server in them, by which Guildhall knows the server again.
const WireGuardServer = "ZmFrZS1wdWJsaWMta2V5LS1vZi10aGUtZmFrZS1sdWQ="

// WireGuardEndpoint is the Endpoint of every WireGuard config the fake hands out.
const WireGuardEndpoint = "192.0.2.10:51820"

type lifeKey struct{}

// New starts a fake Ludus 2.3.11 Community server whose key is an admin key.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{keys: map[string]string{Key: "guildhall", RootKey: "ROOT"}, version: "2.3.11+0eae8f02", admin: true, entitlements: []string{}, cert: newCert(t), ranges: map[string]*Range{}, emails: map[string]string{},
		tickets: map[string]string{}, usedTickets: map[string]bool{}, userRoles: map[string][]string{}, userColls: map[string][]string{}, ownVers: map[string]string{}, globalVers: map[string]string{}, making: map[string]string{}, statusHolds: map[string]statusHold{}, requestHolds: map[string]statusHold{}, lost: map[string]statusHold{}, defaults: map[string]string{}, holds: map[string]chan struct{}{}, failOnce: map[string]int{}, failTimes: map[string]int{}, hidden: map[string]bool{}, held: make(chan string, 8), failDelete: map[string]bool{}, stallDelete: map[string]bool{}, noProcess: map[string]int{}, failRollback: map[string]bool{}, stale: map[string][]string{}, sources: map[string][]byte{}, packerDirs: map[string]bool{}, packerFiles: map[string]string{},
		builtins: []string{"debian-13-x64-server-template", "kali-x64-desktop-template", "win11-22h2-x64-enterprise-template", "win2022-server-x64-template"},
		// A fresh Community server lists these, none built.
		templates: map[string]string{"debian-13-x64-server-template": "", "kali-x64-desktop-template": "", "win11-22h2-x64-enterprise-template": "", "win2022-server-x64-template": ""}}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(s.arrive))
	// Not StartTLS: it installs httptest's own certificate, which would win over GetCertificate.
	srv.Listener = tls.NewListener(srv.Listener, &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		if s.gone.Load() {
			return nil, errors.New("this server is gone")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.cert, nil
	}})
	srv.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
		s.mu.Lock()
		defer s.mu.Unlock()
		return context.WithValue(ctx, lifeKey{}, s.life)
	}
	srv.Start()
	t.Cleanup(srv.Close)
	s.srv = srv
	s.URL = "https://" + srv.Listener.Addr().String()
	return s
}

func (s *Server) SetVersion(v string) { s.mu.Lock(); s.version = v; s.mu.Unlock() }
func (s *Server) SetAdmin(admin bool) { s.mu.Lock(); s.admin = admin; s.mu.Unlock() }

// RedirectTo makes every request answer 307 to the same path on url, as a hijacked proxy might.
func (s *Server) RedirectTo(url string) { s.mu.Lock(); s.redirect = url; s.mu.Unlock() }

// AddUser makes a Ludus user exist, as one created outside Guildhall would.
func (s *Server) AddUser(userID string, admin bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users = append(s.users, ludus.User{UserID: userID, IsAdmin: admin})
}

// HoldEmail gives an email to a Ludus user created outside Guildhall, such as the operator's own.
func (s *Server) HoldEmail(email string) {
	s.mu.Lock()
	s.emails["held:"+email] = email
	s.mu.Unlock()
}

// RemoveUser deletes a Ludus user, as an operator might with `ludus user rm`.
func (s *Server) RemoveUser(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.emails, userID)
	s.users = slices.DeleteFunc(s.users, func(u ludus.User) bool { return u.UserID == userID })
}

// User returns the Ludus user with that ID.
func (s *Server) User(userID string) (ludus.User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userLocked(userID)
}

// SetReservedNumbers sets reserved_range_numbers in the server config.
func (s *Server) SetReservedNumbers(n ...int) { s.mu.Lock(); s.reserved = n; s.mu.Unlock() }

// SetCreateDefaultRange makes each new user get an empty default Range, as create_default_range: true does.
func (s *Server) SetCreateDefaultRange(on bool) { s.mu.Lock(); s.defaultRange = on; s.mu.Unlock() }

// LoseRaceFor makes the next create of Range number n lose to a create racing it.
func (s *Server) LoseRaceFor(n int) { s.mu.Lock(); s.raceNumber = n; s.mu.Unlock() }

// AddRange makes a Range exist, as one created outside Guildhall would.
func (s *Server) AddRange(rangeID string, number int, owner string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ranges[rangeID] = &Range{Range: ludus.Range{RangeID: rangeID, RangeNumber: number, RangeState: "NEVER DEPLOYED"}, Owner: owner}
}

// ReplaceRange puts another Range under the ID at once, with no moment at which Ludus has none.
func (s *Server) ReplaceRange(rangeID string, number int, owner, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ranges[rangeID] = &Range{Range: ludus.Range{RangeID: rangeID, RangeNumber: number, RangeState: "NEVER DEPLOYED", Name: name}, Owner: owner}
}

// SetName names a Range, as the name given at create.
func (s *Server) SetName(rangeID, name string) {
	s.mu.Lock()
	s.ranges[rangeID].Name = name
	s.mu.Unlock()
}

// HideFromList leaves the Range out of /range/all while it is still there, as Ludus 2.3.11 does when it cannot read
// a pool's VMs (and still answers 200).
func (s *Server) HideFromList(rangeID string) {
	s.mu.Lock()
	s.hidden[rangeID] = true
	s.mu.Unlock()
}

// SetOwner gives the Range to another user, so its owner loses access, as ludus range assign and revoke can.
func (s *Server) SetOwner(rangeID, owner string) {
	s.mu.Lock()
	s.ranges[rangeID].Owner = owner
	s.mu.Unlock()
}

// SetVMs replaces the VMs Ludus lists for the Range, as a VM removed or put back in Proxmox would show.
func (s *Server) SetVMs(rangeID string, vms []ludus.VM) {
	s.mu.Lock()
	s.ranges[rangeID].VMs = slices.Clone(vms)
	s.mu.Unlock()
}

// StallRangeReads makes every GET /range wait, unanswered, until release is called or the caller gives up, as a Ludus
// that has stopped answering would.
func (s *Server) StallRangeReads() (release func()) {
	ch := make(chan struct{})
	s.mu.Lock()
	s.stallRange = ch
	s.mu.Unlock()
	return sync.OnceFunc(func() {
		s.mu.Lock()
		s.stallRange = nil
		s.mu.Unlock()
		close(ch)
	})
}

// FailOnce makes the next call of method to path as userID answer 500, after it is logged.
func (s *Server) FailOnce(method, path, userID string) {
	s.FailNext(method, path, userID, http.StatusInternalServerError)
}

// FailTimes makes the next n calls of method to path as userID answer 500, after each is logged.
func (s *Server) FailTimes(method, path, userID string, n int) {
	s.mu.Lock()
	s.failTimes[method+" "+path+"?"+userID] = n
	s.mu.Unlock()
}

// RefuseOnce makes the next call of method to path as userID answer 401, as Ludus does for a key it rejects.
func (s *Server) RefuseOnce(method, path, userID string) {
	s.FailNext(method, path, userID, http.StatusUnauthorized)
}

// FailNext makes the next matching request answer with status.
func (s *Server) FailNext(method, path, userID string, status int) {
	s.mu.Lock()
	s.failOnce[method+" "+path+"?"+userID] = status
	s.mu.Unlock()
}

// Assign gives a user direct access to a Range, as an admin's ludus range assign does.
func (s *Server) Assign(rangeID, userID string) {
	s.mu.Lock()
	s.ranges[rangeID].Grants = append(s.ranges[rangeID].Grants, userID)
	s.mu.Unlock()
}

// SetConfig writes a Range's range config, as the owner's own ludus CLI would.
func (s *Server) SetConfig(rangeID, config string) {
	s.mu.Lock()
	s.ranges[rangeID].Config = config
	s.mu.Unlock()
}

// Stock is what Ludus 2.3.11 installs into every user's own scope that Guildhall checks: ansible.windows, which the
// grader's Windows tasks use (ludus-server/ansible/requirements.yml at 2.3.11).
var Stock = map[string]string{"ansible.windows": "2.7.0"}

// Absent makes SetUserCollection leave a stock collection out of the user's list.
const Absent = "\x00absent"

// SetUserCollection makes Ludus report the user's own copy of a stock collection at version: Absent leaves it out,
// JSONNull reports null and "" an empty version, as for a copy whose MANIFEST.json gives none.
func (s *Server) SetUserCollection(userID, name, version string) {
	s.mu.Lock()
	s.ownVers[userID+" "+name] = version
	s.mu.Unlock()
}

// SetUserCollections gives a Ludus user these collections of its own, replacing any it had.
func (s *Server) SetUserCollections(userID string, names ...string) {
	s.mu.Lock()
	s.userColls[userID] = names
	s.mu.Unlock()
}

// makes marks the held request that is itself making the user.
type makes struct{}

type statusHold struct{ reached, release chan struct{} }

// HoldStatus makes the next read of the Range's status wait until release is called; reached is closed once
// that read has arrived, so a test can act while Guildhall waits for Ludus.
func (s *Server) HoldStatus(rangeID string) (reached <-chan struct{}, release func()) {
	h := statusHold{reached: make(chan struct{}), release: make(chan struct{})}
	s.mu.Lock()
	s.statusHolds[rangeID] = h
	s.mu.Unlock()
	return h.reached, sync.OnceFunc(func() { close(h.release) })
}

// HoldRequest makes the next request of method to path wait until release is called; reached is closed once it
// has arrived.
func (s *Server) HoldRequest(method, path string) (reached <-chan struct{}, release func()) {
	h := statusHold{reached: make(chan struct{}), release: make(chan struct{})}
	s.mu.Lock()
	s.requestHolds[method+" "+path] = h
	s.mu.Unlock()
	return h.reached, sync.OnceFunc(func() { close(h.release) })
}

// LoseReply makes the next request of method to path, or below it, take full effect, but its answer never arrive: done closes once it
// has, and release breaks its connection.
func (s *Server) LoseReply(method, path string) (done <-chan struct{}, release func()) {
	h := statusHold{reached: make(chan struct{}), release: make(chan struct{})}
	s.mu.Lock()
	s.lost[method+" "+path] = h
	s.mu.Unlock()
	return h.reached, sync.OnceFunc(func() { close(h.release) })
}

// During runs f as each request arrives, before it takes effect, with its "METHOD path". The caller waits for it.
func (s *Server) During(f func(call string)) { s.mu.Lock(); s.during = f; s.mu.Unlock() }

// Is reports whether call, a "METHOD path", is step: that path, one below it, or one that a * in step stands for. The VMs of
// a Range are a step of their own, "DELETE /api/v2/range/*/vms", and not its delete.
func Is(call, step string) bool {
	if ok, _ := path.Match(step, call); ok {
		return true
	}
	return strings.HasPrefix(call, step+"/") && !strings.HasSuffix(call, "/vms")
}

func (s *Server) arrive(w http.ResponseWriter, r *http.Request) {
	k := r.Method + " " + r.URL.Path
	s.mu.Lock()
	during := s.during
	var h statusHold
	lost := false
	for p, hold := range s.lost {
		if Is(k, p) {
			h, lost = hold, true
			delete(s.lost, p)
			break
		}
	}
	s.mu.Unlock()
	if during != nil {
		during(k)
	}
	if !lost {
		s.serve(w, r)
		return
	}
	s.serve(httptest.NewRecorder(), r)
	close(h.reached)
	<-h.release
	panic(http.ErrAbortHandler)
}

// SetUserRoles gives a Ludus user these roles of its own, replacing any it had.
func (s *Server) SetUserRoles(userID string, names ...string) {
	s.mu.Lock()
	s.userRoles[userID] = names
	s.mu.Unlock()
}

// JSONNull makes SetGlobalVersion report the version as JSON null, one of the forms Ludus 2.3.11 answers for a role
// with no version (with the string "null" and "(unknown version)").
const JSONNull = "\x00null"

// SetGlobalVersion makes Ludus report a global role or collection at version, as one changed outside Guildhall would be;
// "" removes it from the server.
func (s *Server) SetGlobalVersion(kind, name, version string) {
	s.mu.Lock()
	s.globalVers[kind+" "+name] = version
	s.mu.Unlock()
}

// AddGlobalRole makes a global role of that name exist, as one installed outside Guildhall would.
func (s *Server) AddGlobalRole(name string) {
	s.mu.Lock()
	s.globalRoles = append(s.globalRoles, name)
	s.mu.Unlock()
}

// RemoveRange deletes a Range, as its owner's own ludus CLI would.
func (s *Server) RemoveRange(rangeID string) { s.mu.Lock(); delete(s.ranges, rangeID); s.mu.Unlock() }

// FailDeleteOnce makes the next delete of the Range answer 500 "pool is not empty", as Ludus sometimes does.
func (s *Server) FailDeleteOnce(rangeID string) {
	s.mu.Lock()
	s.failDelete[rangeID] = true
	s.mu.Unlock()
}

// NoProcess makes the next n aborts of the Range's deploy find no process, as just after Ludus took it or once it died.
func (s *Server) NoProcess(rangeID string, n int) {
	s.mu.Lock()
	s.noProcess[rangeID] = n
	s.mu.Unlock()
}

// Outlived names the Ranges deleted while their deploy still ran.
func (s *Server) Outlived() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.outlived)
}

// StallDeleteOnce makes the next delete of the Range never answer and leave it as it is, until the caller gives up.
func (s *Server) StallDeleteOnce(rangeID string) {
	s.mu.Lock()
	s.stallDelete[rangeID] = true
	s.mu.Unlock()
}

// ReportPoweredOff makes Ludus report every VM of the Range powered off while they run, as it can just after a
// snapshot or a power change.
func (s *Server) ReportPoweredOff(rangeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.ranges[rangeID].VMs {
		s.ranges[rangeID].VMs[i].PoweredOn = false
	}
}

// FailRollbackOnce makes the next snapshot rollback of the Range fail on every VM, as a Proxmox lock would.
func (s *Server) FailRollbackOnce(rangeID string) {
	s.mu.Lock()
	s.failRollback[rangeID] = true
	s.mu.Unlock()
}

// Ranges returns a copy of every Range by ID.
func (s *Server) Ranges() map[string]Range {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Range{}
	for k, v := range s.ranges {
		c := *v
		c.Grants = slices.Clone(v.Grants)
		c.VMs = slices.Clone(v.VMs)
		out[k] = c
	}
	return out
}

// Sources names the uploaded sources the server still holds.
func (s *Server) Sources() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.sources))
}

// Installs returns every role, collection, and template install received, in order.
func (s *Server) Installs() []Install {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Install(nil), s.installs...)
}

// TemplateState is "built", "building", or "" for a template not built, and false when Ludus has no such template.
func (s *Server) TemplateState(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.templates[name]
	return st, ok
}

// FailBuild ends a template build unbuilt, as a failed Packer run does.
func (s *Server) FailBuild(name string) { s.mu.Lock(); s.templates[name] = ""; s.mu.Unlock() }

// AddTemplate lists a built template the server does not ship with, as one built from another source.
func (s *Server) AddTemplate(name string) { s.mu.Lock(); s.templates[name] = "built"; s.mu.Unlock() }

// RemoveTemplate takes a template off the server, as one removed outside Guildhall.
func (s *Server) RemoveTemplate(name string) { s.mu.Lock(); delete(s.templates, name); s.mu.Unlock() }

// FinishBuild ends a template build successfully.
func (s *Server) FinishBuild(name string) { s.mu.Lock(); s.templates[name] = "built"; s.mu.Unlock() }

// AppendLog adds text to a Range's deploy log, as a running deploy writes it.
func (s *Server) AppendLog(rangeID, text string) {
	s.mu.Lock()
	s.ranges[rangeID].Log += text
	s.mu.Unlock()
}

// FinishDeploy ends a running deploy with state SUCCESS, ERROR, or ABORTED.
func (s *Server) FinishDeploy(rangeID, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.ranges[rangeID]
	r.RangeState = state
	r.Log += "PLAY RECAP " + state + "\n"
	if state != "SUCCESS" {
		return
	}
	// The VMs the config names, numbered and addressed as Ludus does, plus the router.
	var cfg struct {
		Ludus []struct {
			VMName      string `yaml:"vm_name"`
			VLAN        int    `yaml:"vlan"`
			IPLastOctet int    `yaml:"ip_last_octet"`
			RAMGB       int    `yaml:"ram_gb"`
		} `yaml:"ludus"`
		Router struct {
			RAMGB int `yaml:"ram_gb"`
		} `yaml:"router"`
	}
	yaml.Unmarshal([]byte(r.Config), &cfg)
	base := 100 * (r.RangeNumber + 1)
	// Each VM's RAM in whole GB, as Ludus stores Proxmox's maxmem (utils.go at 2.3.11); the router has 2 unless set.
	routerRAM := 2
	if cfg.Router.RAMGB > 0 {
		routerRAM = cfg.Router.RAMGB
	}
	r.VMs = []ludus.VM{{ProxmoxID: base, Name: rangeID + "-router-debian11-x64", PoweredOn: true, IP: fmt.Sprintf("10.%d.0.254", r.RangeNumber), IsRouter: true, RAM: routerRAM}}
	for i, v := range cfg.Ludus {
		r.VMs = append(r.VMs, ludus.VM{ProxmoxID: base + 1 + i, Name: strings.ReplaceAll(v.VMName, "{{ range_id }}", rangeID), PoweredOn: true,
			IP: fmt.Sprintf("10.%d.%d.%d", r.RangeNumber, v.VLAN, v.IPLastOctet), RAM: v.RAMGB})
	}
}

func (s *Server) SetEntitlements(e []string) { s.mu.Lock(); s.entitlements = e; s.mu.Unlock() }

// RotateCertificate makes the server present a new self-signed certificate, as a swapped server would.
func (s *Server) RotateCertificate(t *testing.T) {
	c := newCert(t)
	s.mu.Lock()
	s.cert = c
	s.life++
	s.mu.Unlock()
	s.srv.CloseClientConnections() // a swapped server is reached on new connections, never a pooled one
}

// Stop ends the server for good, as a host that is gone. It keeps its port, which the next fake would get otherwise, and
// answer on in its place.
func (s *Server) Stop() { s.gone.Store(true); s.srv.CloseClientConnections() }

// CertificatePEM is the current certificate, usable as LUDUS_CA_FILE.
func (s *Server) CertificatePEM() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.cert.Leaf.Raw})
}

func (s *Server) Fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ludus.Fingerprint(s.cert.Leaf)
}

// Calls returns every request received so far.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

// ConsolePassword is the VNC password of every console ticket the fake hands out.
const ConsolePassword = "fake-vnc-password"

// ConsoleTicket returns the name of the VM a console ticket was issued for.
func (s *Server) ConsoleTicket(ticket string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vm, ok := s.tickets[ticket]
	return vm, ok
}

// consoleView is GET /vm/console/view, which Ludus 2.3.11 serves without the API key: the
// one-time ticket is the check (requireAuth in middleware.go). The fake echoes VNC lines.
func (s *Server) consoleView(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.calls = append(s.calls, Call{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), KeyOK: r.Header.Get("X-API-KEY") == Key})
	t := r.URL.Query().Get("ticket")
	_, ok := s.tickets[t]
	ok = ok && !s.usedTickets[t]
	s.usedTickets[t] = true
	s.mu.Unlock()
	if !ok {
		reply(w, http.StatusForbidden, map[string]string{"error": "Invalid or expired ticket"})
		return
	}
	if r.Header.Get("Upgrade") != "websocket" {
		reply(w, http.StatusBadRequest, map[string]string{"error": "fake: want a WebSocket upgrade"})
		return
	}
	conn, rw, _ := w.(http.Hijacker).Hijack()
	defer conn.Close()
	rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Protocol: binary\r\n\r\n")
	rw.Flush()
	line, _ := rw.ReadString('\n')
	rw.WriteString(line)
	rw.Flush()
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v2/vm/console/view" {
		s.consoleView(w, r)
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/api/v2/ranges/create" {
		n := s.creating.Add(1)
		defer s.creating.Add(-1)
		for m := s.mostCreating.Load(); n > m && !s.mostCreating.CompareAndSwap(m, n); m = s.mostCreating.Load() {
		}
		s.mu.Lock()
		d := s.slowCreate
		s.mu.Unlock()
		time.Sleep(d)
	}
	s.mu.Lock()
	h, ok := s.requestHolds[r.Method+" "+r.URL.Path]
	delete(s.requestHolds, r.Method+" "+r.URL.Path)
	if !ok && r.Method == http.MethodGet && r.URL.Path == "/api/v2/range" {
		h, ok = s.statusHolds[r.URL.Query().Get("rangeID")]
		delete(s.statusHolds, r.URL.Query().Get("rangeID"))
	}
	stall := s.stallRange
	s.mu.Unlock()
	if ok {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v2/user" { // it is made while the call runs, and listed at its end
			b, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(b))
			var u ludus.User
			json.Unmarshal(b, &u)
			s.mu.Lock()
			s.making[u.UserID] = u.Name
			s.mu.Unlock()
			defer func() { s.mu.Lock(); delete(s.making, u.UserID); s.mu.Unlock() }()
			r = r.WithContext(context.WithValue(r.Context(), makes{}, true))
		}
		close(h.reached)
		<-h.release
	}
	if stall != nil && r.Method == http.MethodGet && r.URL.Path == "/api/v2/range" {
		select {
		case <-stall:
		case <-r.Context().Done():
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Context().Value(lifeKey{}) != s.life { // it came in on a connection to the server before, and runs late
		panic(http.ErrAbortHandler)
	}
	key := r.Header.Get("X-API-KEY")
	self, keyOK := s.keys[key]
	s.calls = append(s.calls, Call{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), KeyOK: keyOK})
	if k := r.Method + " " + r.URL.Path + "?" + r.URL.Query().Get("userID"); s.failTimes[k] > 0 {
		s.failTimes[k]--
		reply(w, http.StatusInternalServerError, map[string]string{"error": "fake: failed"})
		return
	}
	if k := r.Method + " " + r.URL.Path + "?" + r.URL.Query().Get("userID"); s.failOnce[k] != 0 {
		status := s.failOnce[k]
		delete(s.failOnce, k)
		reply(w, status, map[string]string{"error": "fake: failed once"})
		return
	}
	if ch, ok := s.holds[r.URL.Path]; ok {
		delete(s.holds, r.URL.Path)
		s.mu.Unlock() // other calls go on while this one waits
		select {
		case s.held <- r.URL.Path:
		default:
		}
		<-ch
		s.mu.Lock()
	}
	if s.redirect != "" {
		http.Redirect(w, r, s.redirect+r.URL.Path, http.StatusTemporaryRedirect)
		return
	}
	switch { // the answers of 2.3.11
	case key == "":
		reply(w, http.StatusUnauthorized, map[string]string{"error": "Authentication failed. Provide a valid API key in the X-API-KEY header or a valid JWT token in the Authorization header."})
		return
	case !keyOK:
		reply(w, http.StatusUnauthorized, map[string]string{"error": "Invalid API key"})
		return
	case self == "ROOT" && r.URL.Path != "/api/v2/user":
		reply(w, http.StatusForbidden, map[string]string{"error": "The ROOT key can only be used for user actions"})
		return
	}
	// The admin key acts as another user with ?userID=, and Ludus then checks
	// that user's access to ?rangeID= (userAndRangesLookupMiddleware at 2.3.11).
	q := r.URL.Query()
	if uid := q.Get("userID"); uid != "" && uid != "guildhall" {
		if _, ok := s.userLocked(uid); !ok {
			reply(w, http.StatusBadRequest, map[string]string{"error": "User " + uid + " from query parameter not found"})
			return
		}
	}
	var rng *Range
	if id := q.Get("rangeID"); id != "" {
		if rng = s.ranges[id]; rng == nil {
			reply(w, http.StatusNotFound, map[string]string{"error": "Range " + id + " not found: not in database"})
			return
		}
		if uid := q.Get("userID"); uid != "" && uid != "guildhall" && rng.Owner != uid {
			reply(w, http.StatusForbidden, map[string]string{"error": "User " + uid + " does not have access to range " + id})
			return
		}
	}
	// Saved with each call that names a key, before the call itself (updateLastActiveTimeAndLog at 2.3.11).
	if !s.saveLocked(cmp.Or(q.Get("userID"), self)) {
		reply(w, http.StatusInternalServerError, map[string]string{"error": "Error saving user: ranges: Failed to find all relation records with the provided ids."})
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /api/v2/range/all":
		all := []ludus.Range{}
		for _, x := range s.ranges {
			if !s.hidden[x.RangeID] {
				all = append(all, x.Range)
			}
		}
		reply(w, 200, all)
	case "POST /api/v2/ranges/create":
		var req struct {
			RangeID, Name string
			RangeNumber   int
			UserID        []string
		}
		json.NewDecoder(r.Body).Decode(&req)
		race := req.RangeNumber == s.raceNumber && req.RangeNumber != 0
		if s.ranges[req.RangeID] != nil && !race {
			reply(w, http.StatusConflict, map[string]string{"error": "Range ID " + req.RangeID + " already in use"})
			return
		}
		if race {
			// The unique index catches the race after the earlier checks passed (CreateRange at 2.3.11). The Range that won
			// it is an earlier create of the same one, when that is there by now, or someone else's.
			s.raceNumber = 0
			if s.ranges[req.RangeID] != nil {
				reply(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("Range ID %s or range number %d is already in use", req.RangeID, req.RangeNumber)})
				return
			}
			s.ranges["racer"] = &Range{Range: ludus.Range{RangeID: "racer", RangeNumber: req.RangeNumber, RangeState: "NEVER DEPLOYED"}, Owner: "someone"}
			reply(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("Range ID %s or range number %d is already in use", req.RangeID, req.RangeNumber)})
			return
		}
		if slices.Contains(s.reserved, req.RangeNumber) {
			reply(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("Range number %d is a reserved range number. Edit the reserved_range_numbers array in /opt/ludus/config.yml to use this range number.", req.RangeNumber)})
			return
		}
		for _, x := range s.ranges {
			if x.RangeNumber == req.RangeNumber {
				reply(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("Range number %d already in use", req.RangeNumber)})
				return
			}
		}
		if req.RangeNumber <= 0 || len(req.UserID) != 1 {
			reply(w, http.StatusBadRequest, map[string]string{"error": "fake: want a rangeNumber and one userID"})
			return
		}
		s.ranges[req.RangeID] = &Range{Range: ludus.Range{RangeID: req.RangeID, Name: req.Name, RangeNumber: req.RangeNumber, RangeState: "NEVER DEPLOYED"}, Owner: req.UserID[0]}
		reply(w, http.StatusCreated, map[string]string{"result": "Range " + req.RangeID + " created successfully"})
	case "GET /api/v2/range":
		reply(w, 200, rng.Range)
	case "GET /api/v2/range/config":
		reply(w, 200, map[string]string{"result": rng.Config})
	case "GET /api/v2/ansible":
		// The user's own roles first, then the global ones (GetRolesAndCollections at 2.3.11); global is omitted when false.
		// Ludus installs three roles of its own into every user's scope.
		out := []map[string]any{}
		for _, name := range append([]string{"lae.proxmox", "geerlingguy.packer", "ansible-thoteam.nexus3-oss"}, s.userRoles[q.Get("userID")]...) {
			out = append(out, map[string]any{"name": name, "version": "1.0.0", "type": "role"})
		}
		for _, name := range s.userColls[q.Get("userID")] {
			out = append(out, map[string]any{"name": name, "version": "1.0.0", "type": "collection"})
		}
		// Ludus installs its stock collections into every user's own scope (ludus-server/ansible/requirements.yml).
		for _, name := range slices.Sorted(maps.Keys(Stock)) {
			v, set := s.ownVers[q.Get("userID")+" "+name]
			if !set {
				v = Stock[name]
			}
			switch v {
			case Absent:
			case JSONNull:
				out = append(out, map[string]any{"name": name, "version": nil, "type": "collection"})
			default:
				out = append(out, map[string]any{"name": name, "version": v, "type": "collection"})
			}
		}
		// A galaxy install reports its version; a role uploaded from a tar has no install receipt, so Ludus reports
		// "(unknown version)" (GetRolesAndCollections at 2.3.11). The latest install of a name is the one there.
		type item struct{ kind, name, version string }
		var global []item
		put := func(x item) {
			if i := slices.IndexFunc(global, func(g item) bool { return g.kind == x.kind && g.name == x.name }); i >= 0 {
				global[i] = x
			} else {
				global = append(global, x)
			}
		}
		for _, name := range s.globalRoles {
			put(item{"role", name, "(unknown version)"})
		}
		for _, in := range s.installs {
			if (in.Kind == "role" || in.Kind == "collection") && in.Global {
				v := in.Version
				if in.Files != nil {
					// An uploaded role: Ludus reads meta/version.yml when there is one, and the live 2.3.11 server
					// answered the string "null" for one without.
					v = "null"
					if m := regexp.MustCompile(`(?m)^version:\s*"?([^"\s]+)`).FindStringSubmatch(in.Files["meta/version.yml"]); m != nil {
						v = m[1]
					}
				} else if v == "" {
					v = "(unknown version)"
				}
				put(item{in.Kind, in.Name, v})
			}
		}
		for k, v := range s.globalVers {
			kind, name, _ := strings.Cut(k, " ")
			if v == "" {
				global = slices.DeleteFunc(global, func(g item) bool { return g.kind == kind && g.name == name })
			} else {
				put(item{kind, name, v})
			}
		}
		for _, g := range global {
			var v any = g.version
			if g.version == JSONNull {
				v = nil
			}
			out = append(out, map[string]any{"name": g.name, "version": v, "type": g.kind, "global": true})
		}
		reply(w, 200, out)
	case "PUT /api/v2/range/config":
		f, _, err := r.FormFile("file")
		if err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "file is required"})
			return
		}
		b, _ := io.ReadAll(f)
		if lacks := lacking(b); lacks != "" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "Configuration error: " + lacks})
			return
		}
		rng.Config = string(b)
		reply(w, 200, map[string]string{"result": "Your range config has been successfully updated."})
	case "POST /api/v2/range/deploy":
		if rng.RangeState == "DEPLOYING" {
			reply(w, http.StatusConflict, map[string]string{"error": "The range has an active deployment running."})
			return
		}
		rng.RangeState = "DEPLOYING"
		rng.Log = "PLAY [Set up a router VM]\nTASK [Gathering Facts]\n"
		reply(w, 200, map[string]string{"result": "Range deploy started"})
	case "POST /api/v2/range/abort":
		// As AbortAnsible at 2.3.11, which looks for the processes of the deploy, not at the state.
		if rng.RangeState != "DEPLOYING" || s.noProcess[rng.RangeID] > 0 {
			s.noProcess[rng.RangeID]--
			reply(w, http.StatusInternalServerError, map[string]string{"error": "no ansible process found for range " + rng.RangeID})
			return
		}
		rng.RangeState = "ABORTED"
		reply(w, 200, map[string]string{"result": "Ansible process aborted"})
	case "GET /api/v2/vm/console/ticket":
		// Ludus asks Proxmox as the impersonated user, so only a VM of that user's Ranges is found.
		vmid, _ := strconv.Atoi(q.Get("VMID"))
		for _, x := range s.ranges {
			for _, vm := range x.VMs {
				if vm.ProxmoxID == vmid && (x.Owner == q.Get("userID") || slices.Contains(x.Grants, q.Get("userID"))) {
					t := fmt.Sprintf("PVEVNC:fake-%d-%d", vmid, len(s.tickets))
					s.tickets[t] = vm.Name
					reply(w, 200, map[string]any{"ticket": t, "password": ConsolePassword, "port": 5900})
					return
				}
			}
		}
		reply(w, http.StatusNotFound, map[string]string{"error": "Could not locate VM: not found"})
	case "PUT /api/v2/range/poweroff", "PUT /api/v2/range/poweron":
		var req struct{ Machines []string }
		json.NewDecoder(r.Body).Decode(&req)
		if rng == nil || !slices.Equal(req.Machines, []string{"all"}) {
			reply(w, http.StatusBadRequest, map[string]string{"error": "fake: want a rangeID and machines [all]"})
			return
		}
		for i := range rng.VMs {
			rng.VMs[i].PoweredOn = strings.HasSuffix(r.URL.Path, "poweron")
		}
		reply(w, http.StatusCreated, map[string]string{"result": "range VM power " + strings.TrimPrefix(r.URL.Path, "/api/v2/range/power") + " in progress"})
	case "POST /api/v2/snapshots/create", "POST /api/v2/snapshots/rollback":
		// As CreateSnapshot and RollbackSnapshot at 2.3.11: every VM of the Range when no vmids, 200 with
		// per-VM errors. The fake keeps reporting each VM powered on after a rollback, as Ludus does.
		var req struct {
			Name       string
			Vmids      []int
			IncludeRAM bool
		}
		json.NewDecoder(r.Body).Decode(&req)
		if rng == nil || req.Name == "" || len(req.Vmids) > 0 || req.IncludeRAM {
			reply(w, http.StatusBadRequest, map[string]string{"error": "fake: want a rangeID, a name, no vmids, and no RAM"})
			return
		}
		create := strings.HasSuffix(r.URL.Path, "create")
		has := slices.Contains(rng.Snapshots, req.Name)
		success, errs := []int{}, []map[string]any{}
		for _, vm := range rng.VMs {
			switch {
			case create && has:
				errs = append(errs, map[string]any{"vmid": vm.ProxmoxID, "vmname": vm.Name, "error": "snapshot name '" + req.Name + "' already used"})
			case !create && (!has || s.failRollback[rng.RangeID]):
				errs = append(errs, map[string]any{"vmid": vm.ProxmoxID, "vmname": vm.Name, "error": "snapshot '" + req.Name + "' does not exist"})
			default:
				success = append(success, vm.ProxmoxID)
			}
		}
		if create && !has {
			rng.Snapshots = append(rng.Snapshots, req.Name)
		}
		if !create {
			delete(s.failRollback, rng.RangeID)
		}
		reply(w, 200, map[string]any{"success": success, "errors": errs})
	case "GET /api/v2/range/logs":
		// As GetLogsFromFile at 2.3.11: lines after cursor, and the line count as the new cursor.
		lines := strings.Split(rng.Log, "\n")
		cursor, _ := strconv.Atoi(q.Get("cursor"))
		out := rng.Log
		if len(lines) > cursor {
			out = strings.Join(lines[cursor:], "\n")
		}
		reply(w, 200, map[string]any{"result": out, "cursor": strings.Count(rng.Log, "\n")})
	case "DELETE /api/v2/range":
		if s.stallDelete[rng.RangeID] {
			delete(s.stallDelete, rng.RangeID)
			s.mu.Unlock() // other calls go on while this one hangs
			<-r.Context().Done()
			s.mu.Lock()
			return
		}
		// Ludus takes the delete of a Range under its deploy, which goes on: seen on 2.3.11, a router VM made afterwards.
		if rng.RangeState == "DEPLOYING" && s.noProcess[rng.RangeID] <= 0 {
			s.outlived = append(s.outlived, rng.RangeID)
		}
		if s.failDelete[rng.RangeID] {
			delete(s.failDelete, rng.RangeID)
			reply(w, http.StatusInternalServerError, map[string]string{"error": "failed to remove pool " + rng.RangeID + ": pool is not empty"})
			return
		}
		delete(s.ranges, rng.RangeID)
		reply(w, 200, map[string]string{"result": "Range " + rng.RangeID + " deleted"})
	case "POST /api/v2/ansible/role", "POST /api/v2/ansible/collection":
		var req struct {
			Role, Collection, Version, Action string
			Global, Force                     bool
		}
		json.NewDecoder(r.Body).Decode(&req)
		kind := strings.TrimPrefix(r.URL.Path, "/api/v2/ansible/")
		s.installs = append(s.installs, Install{Kind: kind, Name: req.Role + req.Collection, Version: req.Version, Global: req.Global, Force: req.Force})
		delete(s.globalVers, kind+" "+req.Role+req.Collection) // this install is what is there now
		reply(w, http.StatusCreated, map[string]string{"result": "Successfully installed: " + req.Role + req.Collection})
	case "POST /api/v2/templates":
		var req struct{ Templates []string }
		json.NewDecoder(r.Body).Decode(&req)
		for _, t := range req.Templates {
			if _, ok := s.templates[t]; !ok {
				reply(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("Template '%s' not found", t)})
				return
			}
		}
		for _, t := range req.Templates {
			if s.templates[t] == "" {
				s.templates[t] = "building"
			}
		}
		reply(w, 200, map[string]string{"result": "Template building started - this will take a while. Building 1 template(s) at a time."})
	case "GET /ludus/schemas/range-config.json":
		reply(w, 200, json.RawMessage(configSchema))
	case "GET /api/v2/templates":
		out := []map[string]any{}
		for name, st := range s.templates {
			os := "linux"
			if strings.HasPrefix(name, "win") {
				os = "windows"
			}
			out = append(out, map[string]any{"name": name, "built": st == "built", "status": st, "os": os})
		}
		reply(w, 200, out)
	case "GET /api/v2/sources":
		reply(w, 200, []map[string]string{{"sourceID": "training-labs", "name": "Training labs", "type": "git", "description": "Practice environments at https://hidden.example/labs", "license": "Apache-2.0", "lastSyncStatus": "success", "url": "https://hidden.example/repo", "lastSyncError": "hidden.example"}})
	case "GET /api/v2/sources/training-labs/catalog":
		reply(w, 200, map[string]any{"sourceID": "training-labs", "blueprints": map[string]any{
			"items":               []any{map[string]any{"name": "Directory lab", "id": "directory", "description": "A domain controller and a member server.", "installedVersion": "git@hidden.example:team/repo", "version": "1.0.0", "state": "not_installed", "requiredTemplates": []string{"windows-training"}, "requiredCollections": []string{"classroom.directory"}}},
			"requiredCollections": []any{map[string]string{"name": "https://hidden.example/private", "type": "git", "fqcn": "classroom.directory", "version": "1.2.0", "state": "installed"}},
		}, "templates": []any{map[string]string{"name": "windows-training", "state": "installed"}}})
	case "GET /api/v2/sources/missing/catalog":
		reply(w, 404, map[string]string{"error": "missing at hidden.example"})
	case "POST /api/v2/sources":
		// As CreateSource at 2.3.11: an upload source is registered from its archive, up to 50 MB.
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		f, _, err := r.FormFile("archive")
		if err != nil || r.FormValue("type") != "upload" || r.FormValue("id") == "" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "fake: want an id, type upload, and an archive"})
			return
		}
		b, _ := io.ReadAll(f)
		if len(b) > 50<<20 {
			reply(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "archive too large"})
			return
		}
		s.sources[r.FormValue("id")] = b
		reply(w, 200, map[string]any{"sourceID": r.FormValue("id"), "catalog": map[string]any{}})
	case "DELETE /api/v2/sources/" + strings.TrimPrefix(r.URL.Path, "/api/v2/sources/"):
		delete(s.sources, strings.TrimPrefix(r.URL.Path, "/api/v2/sources/"))
		reply(w, 200, map[string]string{"result": "source deleted"})
	case "POST /api/v2/sources/" + strings.TrimPrefix(strings.TrimSuffix(r.URL.Path, "/install"), "/api/v2/sources/") + "/install":
		// As InstallSource and registerTemplates at 2.3.11: each template's result, inside a 200.
		archive, ok := s.sources[strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v2/sources/"), "/install")]
		var req struct {
			Selection struct{ Templates []string }
			Force     bool
		}
		json.NewDecoder(r.Body).Decode(&req)
		if !ok {
			reply(w, http.StatusNotFound, map[string]string{"error": "source not found"})
			return
		}
		files := untarTemplates(archive) // the fake takes a template's folder name as its name
		results := []map[string]any{}
		for _, name := range req.Selection.Templates {
			_, has := s.templates[name]
			switch {
			case files[name] == nil:
				reply(w, http.StatusBadRequest, map[string]string{"error": "selection not available: " + name})
				return
			case slices.Contains(s.builtins, name):
				results = append(results, map[string]any{"name": name, "ok": false, "message": fmt.Sprintf("template %q matches a built-in template name and cannot be installed from a source", name)})
				continue
			case has && !req.Force: // kept as it is, silently
			default:
				s.installs = append(s.installs, Install{Kind: "template", Name: name, Files: files[name], Force: req.Force})
				if !has {
					s.templates[name] = ""
				}
			}
			results = append(results, map[string]any{"name": name, "ok": true})
		}
		reply(w, 200, map[string]any{"sourceID": "", "templateResults": results})
	case "DELETE /api/v2/template/" + strings.TrimPrefix(r.URL.Path, "/api/v2/template/"):
		name := strings.TrimPrefix(r.URL.Path, "/api/v2/template/")
		// As DeleteTemplate at 2.3.11: only the packer file's own folder goes, so the top folder of a template whose
		// packer file sits in a subfolder stays.
		if _, ok := s.templates[name]; !ok {
			reply(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("Template '%s' not found", name)})
			return
		}
		for _, x := range s.ranges { // Ranges are linked clones of their templates (seen live on 2.3.11)
			if strings.Contains(x.Config, "template: "+name) {
				reply(w, http.StatusConflict, map[string]string{"error": "base volume 'local:101/base-101-disk-0.qcow2' is still in use by linked cloned"})
				return
			}
		}
		delete(s.templates, name)
		if root, rest, _ := strings.Cut(s.packerFiles[name], "/"); root != "" && !strings.Contains(rest, "/") {
			delete(s.packerDirs, root)
		}
		delete(s.packerFiles, name)
		reply(w, 200, map[string]string{"result": fmt.Sprintf("Template '%s' removed", name)})
	case "GET /api/v2/templates/status":
		out := []map[string]string{}
		for name, st := range s.templates {
			if st == "building" {
				out = append(out, map[string]string{"template": name, "user": "guildhall"})
			}
		}
		reply(w, 200, out)
	case "GET /api/v2/", "GET /api/v2":
		reply(w, 200, map[string]string{"result": "Ludus Server " + s.version + " - community license", "version": s.version})
	case "GET /api/v2/user":
		u, ok := s.userLocked(self)
		if self == "guildhall" || !ok {
			u.IsAdmin = s.admin
		}
		reply(w, 200, []map[string]any{{"name": self, "userID": self, "isAdmin": u.IsAdmin}})
	case "GET /api/v2/user/all":
		all := append([]ludus.User{{UserID: "guildhall", IsAdmin: s.admin}}, s.users...)
		reply(w, 200, all)
	case "GET /api/v2/user/apikey":
		uid := q.Get("userID")
		if uid == "" || uid == "guildhall" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "fake: want the userID of a non-admin user"})
			return
		}
		reply(w, http.StatusCreated, map[string]any{"result": map[string]string{"apiKey": "fake-user-key-" + rand.Text(), "userID": uid}})
	case "POST /api/v2/user":
		var u struct {
			UserID, Name, Email string
			IsAdmin             bool
		}
		json.NewDecoder(r.Body).Decode(&u)
		for _, e := range s.users {
			if e.UserID == u.UserID {
				reply(w, http.StatusBadRequest, map[string]string{"error": "User with that ID already exists"})
				return
			}
		}
		if u.Email == "" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "Email is required"})
			return
		}
		// One still being made is in no list yet, but its host user and its pool are there (AddUser at 2.3.11).
		mine := r.Context().Value(makes{}) != nil
		if !mine && slices.Contains(slices.Collect(maps.Values(s.making)), u.Name) {
			reply(w, http.StatusBadRequest, map[string]string{"error": "User with that name already exists on the host system. Ludus uses the PAM for user authentication, so you must use a unique username for each Ludus user."})
			return
		}
		if _, pool := s.making[u.UserID]; pool && !mine {
			reply(w, http.StatusBadRequest, map[string]string{"error": "Pool with the name " + u.UserID + " already exists"})
			return
		}
		if s.ranges[u.UserID] != nil { // the pool of a deleted user's default Range, which DeleteUser leaves (AddUser at 2.3.11)
			reply(w, http.StatusBadRequest, map[string]string{"error": "Pool with the name " + u.UserID + " already exists"})
			return
		}
		if slices.Contains(slices.Collect(maps.Values(s.emails)), u.Email) { // Ludus 2.3.11 answers this with a 500
			reply(w, http.StatusInternalServerError, map[string]string{"error": "Error provisioning user: saving user: email: Value must be unique."})
			return
		}
		s.emails[u.UserID] = u.Email
		s.users = append(s.users, ludus.User{UserID: u.UserID, Name: u.Name, IsAdmin: u.IsAdmin})
		if s.defaultRange { // the next free number, as findNextAvailableRangeNumber does
			n := 1
			for s.numberUsedLocked(n) {
				n++
			}
			s.ranges[u.UserID] = &Range{Range: ludus.Range{RangeID: u.UserID, RangeNumber: n, RangeState: "NEVER DEPLOYED"}, Owner: u.UserID}
		}
		reply(w, http.StatusCreated, map[string]any{"userID": u.UserID, "name": u.Name, "isAdmin": u.IsAdmin, "apiKey": u.UserID + ".fake-user-key"})
	case "DELETE /api/v2/user/" + strings.TrimPrefix(r.URL.Path, "/api/v2/user/"):
		// Ludus keeps the user's ranges but its default one (DeleteUser at 2.3.11).
		uid := strings.TrimPrefix(r.URL.Path, "/api/v2/user/")
		if _, ok := s.userLocked(uid); !ok {
			reply(w, http.StatusInternalServerError, map[string]string{"error": "User was not found in the Ludus database: sql: no rows in result set"})
			return
		}
		s.users = slices.DeleteFunc(s.users, func(u ludus.User) bool { return u.UserID == uid })
		delete(s.emails, uid)
		if q.Get("deleteDefaultRange") == "true" { // the user's default now, whichever Range that is (DeleteUser at 2.3.11)
			def := uid
			if d, ok := s.defaults[uid]; ok {
				def = d
			}
			delete(s.ranges, def)
		}
		delete(s.defaults, uid)
		reply(w, 200, map[string]string{"result": "User deleted"})
	case "GET /api/v2/user/wireguard":
		if _, ok := s.userLocked(r.URL.Query().Get("userID")); !ok {
			reply(w, http.StatusBadRequest, map[string]string{"error": "User from query parameter not found"})
			return
		}
		// The Ludus template (ludus-api/wireguard.go at 2.3.11), granted no Ranges yet.
		reply(w, 200, map[string]any{"result": map[string]string{"wireGuardConfig": cmp.Or(s.wireGuard, "[Interface]\nPrivateKey = "+WireGuardKey+"\nAddress = 198.51.100.7/32\n\n[Peer]\nPublicKey = "+WireGuardServer+"\nEndpoint = "+WireGuardEndpoint+"\nAllowedIPs = 198.51.100.1/32\nPersistentKeepalive = 25\n")}})
	case "GET /api/v2/license":
		reply(w, 200, map[string]any{"active": true, "entitlements": s.entitlements, "licensed_to": "", "message": "community license", "expires_at": nil})
	case "PUT /api/v2/templates":
		// As PutTemplateTar at 2.3.11: a plain tar with one root folder, installed into the
		// caller's packer folder; without force, a root folder already there, or a template name the server has, is an
		// error and nothing changes. The name is the packer file's, as Ludus evaluates it.
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		force, err := strconv.ParseBool(r.FormValue("force"))
		if err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "Invalid boolean value"})
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "File retrieval failed"})
			return
		}
		defer f.Close()
		root, packer, files := "", "", map[string]string{}
		tr := tar.NewReader(f)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			} else if err != nil {
				reply(w, http.StatusBadRequest, map[string]string{"error": "Invalid tar archive: " + err.Error()})
				return
			}
			top, rel, _ := strings.Cut(strings.TrimSuffix(hdr.Name, "/"), "/")
			if root != "" && top != root {
				reply(w, http.StatusBadRequest, map[string]string{"error": "Tar must contain a single root directory"})
				return
			}
			root = top
			if hdr.Typeflag == tar.TypeReg {
				b, _ := io.ReadAll(tr)
				files[rel] = string(b)
				if strings.HasSuffix(rel, ".pkr.hcl") {
					packer = rel
				}
			}
		}
		if root == "" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "Tar must contain a single root directory"})
			return
		}
		if s.packerDirs[root] && !force {
			reply(w, http.StatusBadRequest, map[string]string{"error": "Template already exists, use --force to overwrite it"})
			return
		}
		name := packerName(files[packer])
		_, has := s.templates[name]
		switch {
		case packer == "":
			reply(w, http.StatusInternalServerError, map[string]string{"error": "No packer file (*.pkr.hcl or *.pkr.json) found in the tar!"})
		case slices.Contains(s.builtins, name) || has && !force:
			reply(w, http.StatusInternalServerError, map[string]string{"error": "The uploaded template name is already present on the server. Template names must be unique."})
		default:
			s.installs = append(s.installs, Install{Kind: "template", Name: name, Files: files, Force: force})
			s.packerDirs[root], s.packerFiles[name] = true, root+"/"+packer
			if !has {
				s.templates[name] = ""
			}
			reply(w, 200, map[string]string{"result": "Successfully added template"})
		}
	case "PUT /api/v2/ansible/role/fromtar":
		// As InstallRoleFromTar at 2.3.11: the role is named after the file, and global needs an admin.
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		global, force := r.FormValue("global") == "true", r.FormValue("force") == "true"
		if global && !s.admin {
			reply(w, http.StatusForbidden, map[string]string{"error": "Only administrators can perform global ansible actions"})
			return
		}
		f, h, err := r.FormFile("file")
		if err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "File retrieval failed"})
			return
		}
		defer f.Close()
		name := strings.TrimSuffix(strings.TrimSuffix(h.Filename, ".gz"), ".tar")
		files := map[string]string{}
		tr := tar.NewReader(f)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			} else if err != nil {
				reply(w, http.StatusInternalServerError, map[string]string{"error": "Unable to install the ansible role: " + err.Error()})
				return
			}
			rel, ok := strings.CutPrefix(hdr.Name, name+"/")
			if !ok { // ansible-galaxy finds the role under one top directory
				reply(w, http.StatusInternalServerError, map[string]string{"error": "fake: tar entry " + hdr.Name + " is not under " + name + "/"})
				return
			}
			if hdr.Typeflag == tar.TypeReg {
				b, _ := io.ReadAll(tr)
				files[rel] = string(b)
			}
		}
		s.installs = append(s.installs, Install{Kind: "role", Name: name, Files: files, Global: global, Force: force})
		delete(s.globalVers, "role "+name)
		reply(w, http.StatusCreated, map[string]string{"result": "Successfully installed role"})
	default:
		if rid, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/v2/ranges/"), "/users"); ok && r.Method == "GET" {
			// ListRangeUsers at 2.3.11: every user with direct access, the owner and any granted.
			g := s.ranges[rid]
			if g == nil {
				reply(w, http.StatusNotFound, map[string]string{"error": "Range " + rid + " not found"})
				return
			}
			out := []map[string]any{}
			for _, uid := range append([]string{g.Owner}, g.Grants...) {
				if uid != "" {
					out = append(out, map[string]any{"userID": uid, "name": uid, "accessType": "Direct"})
				}
			}
			reply(w, 200, out)
			return
		}
		if rid, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/v2/range/"), "/vms"); ok && r.Method == "DELETE" {
			// DeleteRangeVMs at 2.3.11: the Range stays, without a machine.
			g := s.ranges[rid]
			if g == nil {
				reply(w, http.StatusInternalServerError, map[string]string{"error": "sql: no rows in result set"})
				return
			}
			g.VMs, g.RangeState = nil, "DESTROYED"
			reply(w, 200, map[string]string{"result": "Range VMs Destroyed"})
			return
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, "/api/v2/ranges/"); ok && (r.Method == "POST" || r.Method == "DELETE") {
			// Messages as a Ludus 2.3.11 Community answers them.
			parts := strings.Split(rest, "/")
			if len(parts) != 3 || (parts[0] == "assign") != (r.Method == "POST") || (parts[0] != "assign" && parts[0] != "revoke") {
				reply(w, http.StatusNotFound, map[string]string{"error": "not found"})
				return
			}
			uid, rid := parts[1], parts[2]
			g := s.ranges[rid]
			if _, ok := s.userLocked(uid); !ok || g == nil {
				reply(w, http.StatusNotFound, map[string]string{"error": "User or range not found"})
				return
			}
			has := slices.Contains(g.Grants, uid)
			switch {
			case parts[0] == "assign" && has:
				reply(w, http.StatusConflict, map[string]string{"error": "User " + uid + " already has access to range " + rid})
			case parts[0] == "assign":
				g.Grants = append(g.Grants, uid)
				reply(w, http.StatusCreated, map[string]string{"result": "Range " + rid + " assigned to user " + uid + " successfully"})
			case !has:
				reply(w, http.StatusConflict, map[string]string{"error": "User " + uid + " does not have access to range " + rid})
			default:
				g.Grants = slices.DeleteFunc(g.Grants, func(x string) bool { return x == uid })
				reply(w, 200, map[string]string{"result": "Range " + rid + " access revoked from user " + uid + " successfully"})
			}
			return
		}
		reply(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// lacking names a setting that Ludus needs of each VM and config does not have. Its schema refuses much more.
func lacking(config []byte) string {
	var c struct{ Ludus []map[string]any }
	if err := yaml.Unmarshal(config, &c); err != nil {
		return err.Error()
	}
	for _, vm := range c.Ludus {
		for _, k := range []string{"vm_name", "hostname", "template", "vlan", "ip_last_octet", "ram_gb", "cpus"} {
			if vm[k] == nil {
				return fmt.Sprintf("%v: %s is required", vm["vm_name"], k)
			}
		}
	}
	return ""
}

// untarTemplates reads a gzipped source's templates/<name>/ files, by template and path inside it.
func untarTemplates(archive []byte) map[string]map[string]string {
	out := map[string]map[string]string{}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return out
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err != nil {
			return out
		}
		name, rel, ok := strings.Cut(strings.TrimPrefix(hdr.Name, "templates/"), "/")
		if !ok || !strings.HasPrefix(hdr.Name, "templates/") {
			continue
		}
		if out[name] == nil {
			out[name] = map[string]string{}
		}
		b, _ := io.ReadAll(tr)
		out[name][rel] = string(b)
	}
}

func (s *Server) numberUsedLocked(n int) bool {
	if slices.Contains(s.reserved, n) {
		return true
	}
	for _, x := range s.ranges {
		if x.RangeNumber == n {
			return true
		}
	}
	return false
}

func (s *Server) userLocked(userID string) (ludus.User, bool) {
	if userID == "guildhall" { // whose key it is
		return ludus.User{UserID: userID, IsAdmin: s.admin}, true
	}
	for _, u := range s.users {
		if u.UserID == userID {
			return u, true
		}
	}
	return ludus.User{}, false
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// newCert makes a self-signed certificate for 127.0.0.1, like Proxmox's own.
func newCert(t *testing.T) *tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "ludus"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
}

// packerName is the template name Ludus evaluates from a packer file, as extractPackerTemplateName in
// api_template_management.go at 2.3.11: each source block's vm_name evaluated with the variables' defaults and the
// locals, the first that gives a string, else the vm_name variable's default.
func packerName(src string) string {
	file, diags := hclsyntax.ParseConfig([]byte(src), "packer.pkr.hcl", hcl.InitialPos)
	if diags.HasErrors() {
		return ""
	}
	content, _, _ := file.Body.PartialContent(&hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{
		{Type: "variable", LabelNames: []string{"name"}}, {Type: "locals"}, {Type: "source", LabelNames: []string{"type", "name"}},
	}})
	ctx := &hcl.EvalContext{Variables: map[string]cty.Value{}}
	vars, locals := map[string]cty.Value{}, map[string]cty.Value{}
	str := func(e hcl.Expression) string {
		v, d := e.Value(ctx)
		if d.HasErrors() || !v.IsWhollyKnown() || v.IsNull() || v.Type() != cty.String {
			return ""
		}
		return strings.TrimSpace(v.AsString())
	}
	for _, b := range content.Blocks.OfType("variable") {
		c, _, _ := b.Body.PartialContent(&hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "default"}}})
		if a, ok := c.Attributes["default"]; ok {
			if v, d := a.Expr.Value(ctx); !d.HasErrors() && v.IsWhollyKnown() && !v.IsNull() {
				vars[b.Labels[0]] = v
			}
		}
	}
	ctx.Variables["var"] = cty.ObjectVal(vars)
	for _, b := range content.Blocks.OfType("locals") {
		attrs, _ := b.Body.JustAttributes()
		for n, a := range attrs {
			if v, d := a.Expr.Value(ctx); !d.HasErrors() && v.IsWhollyKnown() && !v.IsNull() {
				locals[n] = v
			}
		}
	}
	if len(locals) > 0 {
		ctx.Variables["local"] = cty.ObjectVal(locals)
	}
	for _, b := range content.Blocks.OfType("source") {
		c, _, d := b.Body.PartialContent(&hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "vm_name"}}})
		if a, ok := c.Attributes["vm_name"]; ok && !d.HasErrors() {
			if n := str(a.Expr); n != "" {
				return n
			}
		}
	}
	if v, ok := vars["vm_name"]; ok && v.Type() == cty.String {
		return strings.TrimSpace(v.AsString())
	}
	return ""
}
